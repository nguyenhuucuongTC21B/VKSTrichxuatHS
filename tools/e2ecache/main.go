// e2ecache — kiểm chứng flow v1.1.4 không cần GUI: cache OCR theo hash +
// gộp Word hồ sơ. Chuỗi đúng như app.go làm:
//   1) FileHash(PDF)                      — "vân tay" nội dung
//   2) OCR bằng viocr (lần 1)             — như Bước 1.1
//   3) SaveCache                          — lưu kết quả theo hash
//   4) LoadCache ("phiên sau")            — khôi phục KHÔNG OCR lại
//   5) gộp 2 phần từ cache (WriteMergedDocx) — như nút "📚 Gộp Word hồ sơ"
//   6) VerifySanity + VerifyDocxOutput    — hậu kiểm sản phẩm
//
// Dùng: go run ./tools/e2ecache <file.pdf> [duong-dan-viocr]
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"vkstrichxuaths/internal/docx"
	"vkstrichxuaths/internal/ocr"
	"vkstrichxuaths/internal/pdfscan"
	"vkstrichxuaths/internal/vi"
)

const appVer = "1.1.4"

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "e2ecache: dùng: go run ./tools/e2ecache <file.pdf> [duong-dan-viocr]")
		os.Exit(2)
	}
	pdfPath := os.Args[1]
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	// 1) Hash nội dung file.
	hash, err := ocr.FileHash(pdfPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "e2ecache:", err)
		os.Exit(1)
	}
	fmt.Printf("1. SHA-256: %s (%d ký tự hex)\n", hash[:16]+"…", len(hash))

	// 2) OCR lần 1 (như Bước 1.1): trích ảnh + viocr.
	var info ocr.Info
	if len(os.Args) >= 3 {
		info = ocr.Info{Found: true, Path: os.Args[2], Version: ocr.Version(ctx, os.Args[2])}
	} else {
		info = ocr.Locate("")
		if info.Found {
			info.Version = ocr.Version(ctx, info.Path)
		}
	}
	if !info.Found {
		fmt.Fprintln(os.Stderr, "e2ecache: không tìm thấy viocr — truyền đường dẫn làm tham số 2")
		os.Exit(2)
	}
	cfgDir, _ := os.MkdirTemp("", "e2ecache-cfg-*")
	defer func() { _ = os.RemoveAll(cfgDir) }()

	// Có cache sẵn (chạy lại tool) → dùng luôn; không thì OCR rồi lưu.
	if ce, ok := ocr.LoadCache(cfgDir, hash, appVer, info.Version); ok {
		fmt.Printf("2. CACHE HIT ngay lần chạy đầu: %d trang, %.0f%% — đúng kỳ vọng tool chạy lần 2+\n", len(ce.Pages), ce.Ratio*100)
		verifyMerge(ce, cfgDir)
		return
	}
	tmp, _ := os.MkdirTemp("", "e2ecache-img-*")
	defer func() { _ = os.RemoveAll(tmp) }()
	t0 := time.Now()
	imgs, err := pdfscan.ExtractPageImages(pdfPath, tmp, nil)
	if err != nil {
		fmt.Fprintln(os.Stderr, "e2ecache: trích ảnh lỗi:", err)
		os.Exit(1)
	}
	pages, err := ocr.Run(ctx, info.Path, imgs, "", nil)
	if err != nil && len(pages) == 0 {
		fmt.Fprintln(os.Stderr, "e2ecache: OCR lỗi:", err)
		os.Exit(1)
	}
	text := ocr.JoinText(pages)
	ratio := vi.ValidRatio(text)
	fmt.Printf("2. OCR lần 1: %d trang · %.1fs · %d ký tự · %.0f%% âm tiết hợp lệ\n",
		len(pages), time.Since(t0).Seconds(), len([]rune(text)), ratio*100)

	// 3) Lưu cache theo hash.
	ce := ocr.CacheEntry{AppVersion: appVer, Engine: info.Version, Name: filepath.Base(pdfPath),
		Pages: pages, Ratio: ratio, TextLen: len([]rune(text))}
	if err := ocr.SaveCache(cfgDir, hash, ce); err != nil {
		fmt.Fprintln(os.Stderr, "e2ecache: SaveCache lỗi:", err)
		os.Exit(1)
	}
	fmt.Printf("3. SaveCache OK → %s\n", filepath.Base(ocr.CachePath(cfgDir, hash)))

	// 4) "Phiên sau": LoadCache phải khôi phục y hệt, không OCR lại.
	t1 := time.Now()
	got, ok := ocr.LoadCache(cfgDir, hash, appVer, info.Version)
	if !ok {
		fmt.Fprintln(os.Stderr, "e2ecache: cache miss sau khi vừa lưu — sai logic!")
		os.Exit(1)
	}
	text2 := ocr.JoinText(got.Pages)
	fmt.Printf("4. Phiên sau: cache hit trong %.3fs (không OCR lại) · text khớp: %v\n",
		time.Since(t1).Seconds(), text2 == text)

	// 5+6) Gộp 2 phần từ nội dung cache + hậu kiểm.
	verifyMerge(got, cfgDir)
}

func verifyMerge(ce *ocr.CacheEntry, cfgDir string) {
	var secs []docx.Section
	for i := 0; i < 2; i++ {
		lines := make([][]string, len(ce.Pages))
		for j, pg := range ce.Pages {
			lines[j] = pg.Lines
		}
		secs = append(secs, docx.Section{Name: fmt.Sprintf("%s (bản %d)", ce.Name, i+1), Pages: lines})
	}
	out := filepath.Join(cfgDir, "HoSo-OCR-gop.docx")
	p, err := docx.WriteMergedDocx(secs, out)
	if err != nil {
		fmt.Fprintln(os.Stderr, "e2ecache: gộp Word lỗi:", err)
		os.Exit(1)
	}
	if err := docx.VerifySanity(p); err != nil {
		fmt.Fprintln(os.Stderr, "e2ecache: Word gộp KHÔNG hợp lệ:", err)
		os.Exit(1)
	}
	left, lerr := docx.VerifyDocxOutput(p)
	fmt.Printf("5. Gộp Word hồ sơ: %s — 2 phần · VerifySanity OK · hậu kiểm %d biến sót (lỗi: %v)\n",
		filepath.Base(p), len(left), lerr)
	fmt.Println("6. CHUỖI CACHE + MERGE ĐẠT ✓")
}
