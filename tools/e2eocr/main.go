// e2eocr — công cụ chẩn đoán đường OCR end-to-end của VKSTrichxuatHS (v1.1.2+),
// không cần GUI. Dùng để kiểm chứng: PDF scan → trích ảnh trang (pdfscan) →
// viocr.exe nhận dạng (ocr) → chấm chất lượng âm tiết (vi) → [tuỳ chọn] xuất
// file Word từ nội dung OCR (--docx của viocr).
//
// Cách dùng:
//
//	go run ./tools/e2eocr <file-pdf-scan> [duong-dan-viocr] [file-xuat.docx]
//
// In từng bước kèm số liệu (số trang, thời gian, tỉ lệ âm tiết) — chính là
// các tiêu chí nghiệm thu hiển thị ở Bước 1.1 của giao diện.
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"vkstrichxuaths/internal/docx"
	"vkstrichxuaths/internal/ocr"
	"vkstrichxuaths/internal/pdfscan"
	"vkstrichxuaths/internal/vi"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "e2eocr: dùng: go run ./tools/e2eocr <file.pdf> [duong-dan-viocr] [file-xuat.docx]")
		os.Exit(2)
	}
	pdfPath := os.Args[1]
	docxPath := ""
	if len(os.Args) >= 4 {
		docxPath = os.Args[3]
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	// 1) Tìm engine viocr.
	var info ocr.Info
	if len(os.Args) >= 3 {
		info = ocr.Info{Found: true, Path: os.Args[2], Version: ocr.Version(ctx, os.Args[2])}
	} else {
		info = ocr.Locate("")
		if info.Found && info.Version == "" {
			info.Version = ocr.Version(ctx, info.Path)
		}
	}
	if !info.Found {
		fmt.Fprintln(os.Stderr, "e2eocr: không tìm thấy viocr — truyền đường dẫn làm tham số thứ 2")
		os.Exit(2)
	}
	fmt.Printf("1. Engine viocr: %s (version %s)\n", info.Path, info.Version)

	// 2) Trích ảnh trang.
	tmp, err := os.MkdirTemp("", "e2eocr-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, "e2eocr:", err)
		os.Exit(1)
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	t0 := time.Now()
	imgs, err := pdfscan.ExtractPageImages(pdfPath, tmp, func(i, n int) {
		fmt.Printf("   trích ảnh trang %d/%d\n", i, n)
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "e2eocr: trích ảnh lỗi:", err)
		os.Exit(1)
	}
	fmt.Printf("2. Trích ảnh: %d trang trong %.1fs\n", len(imgs), time.Since(t0).Seconds())

	// 3) OCR bằng viocr (docxPath != "" → viocr tự viết Word sau OCR).
	t1 := time.Now()
	pages, err := ocr.Run(ctx, info.Path, imgs, docxPath, func(i, n int) {
		fmt.Printf("   OCR trang %d/%d\n", i, n)
	})
	if err != nil && len(pages) == 0 {
		fmt.Fprintln(os.Stderr, "e2eocr: OCR lỗi:", err)
		os.Exit(1)
	}
	fmt.Printf("3. OCR viocr: %d/%d trang trong %.1fs (avg %.2fs/trang)\n",
		len(pages), len(imgs), time.Since(t1).Seconds(), time.Since(t1).Seconds()/float64(max(1, len(imgs))))

	// 4) Ghép văn bản + chấm chất lượng.
	text := ocr.JoinText(pages)
	ratio := vi.ValidRatio(text)
	fmt.Printf("4. Văn bản: %d ký tự · tỉ lệ âm tiết hợp lệ %.0f%% (ngưỡng %.0f%% → %s)\n",
		len([]rune(text)), ratio*100, vi.Threshold*100, gateLabel(ratio))
	if docxPath != "" {
		if _, serr := os.Stat(docxPath); serr == nil {
			if verr := docx.VerifySanity(docxPath); verr != nil {
				fmt.Printf("5. Word %s: KHÔNG hợp lệ — %v\n", docxPath, verr)
			} else if left, lerr := docx.VerifyDocxOutput(docxPath); lerr == nil {
				fmt.Printf("5. Word %s: hợp lệ · hậu kiểm %d biến sót (OCR không sinh biến)\n", docxPath, len(left))
			}
		} else {
			fmt.Printf("5. Word %s: KHÔNG được tạo\n", docxPath)
		}
	}
	fmt.Println("--- 10 dòng đầu ---")
	count := 0
	for _, line := range splitLines(text) {
		fmt.Println("  " + line)
		count++
		if count >= 10 {
			break
		}
	}
	if err != nil {
		fmt.Println("⚠ cảnh báo:", err)
	}
}

func gateLabel(r float64) string {
	if r >= vi.Threshold {
		return "ĐẠT"
	}
	return "KHÔNG ĐẠT — cân nhắc scan lại"
}

func splitLines(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}
