// Package ocr — cầu nối gọi engine viocr (github.com/nguyenhuucuongTC21B/viocr)
// chạy cạnh VKSTrichxuatHS.exe. viocr là dự án OCR tiếng Việt riêng của cùng
// tác giả: PP-OCRv5 det → VietOCR rec, model + ONNX Runtime nhúng trong 1 exe.
//
// Quy ước giao tiếp (đọc từ main.go của viocr):
//   viocr.exe --json --quiet anh1.jpg anh2.png ... [--docx ra.docx]
//   → stdout: mỗi ảnh 1 dòng JSON {file,width,height,lines,results,ms}
//   → stderr: log tiến trình (bỏ qua khi --quiet)
//   → exit 0 thành công; exit 1 có file lỗi
//   → --docx: viocr tự viết file Word từ kết quả OCR (v3.0 "OCR ảnh → Word")
// VKST chỉ cần trường "lines" (các dòng chữ theo thứ tự đọc) của từng ảnh trang.
package ocr

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Info mô tả trạng thái engine viocr tìm thấy.
type Info struct {
	Found   bool   `json:"found"`
	Path    string `json:"path"`
	Version string `json:"version"`
}

// PageResult là kết quả OCR 1 ảnh trang.
type PageResult struct {
	File   string   `json:"file"`
	Width  int      `json:"width"`
	Height int      `json:"height"`
	Lines  []string `json:"lines"`
	Ms     float64  `json:"ms"`
}

// Candidates — các tên file exe viocr có thể có khi đặt cạnh VKSTrichxuatHS.exe.
var Candidates = []string{"viocr.exe", "viocr-windows-x64.exe", "viocr-linux-x64", "viocr"}

// Locate tìm viocr: 1) cạnh exe VKST (hoặc thư mục làm việc khi chạy dev);
// 2) đường dẫn người dùng đã chọn (file viocr-path.txt trong cfgDir);
// 3) PATH hệ thống. Không gọi mạng, không chạy exe — chỉ tra tên file.
func Locate(cfgDir string) Info {
	var dirs []string
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Dir(exe))
	}
	if wd, err := os.Getwd(); err == nil {
		dirs = append(dirs, wd)
	}
	// Đường dẫn người dùng đã cấu hình — ưu tiên cao nhất nếu còn tồn tại.
	if cfgDir != "" {
		if b, err := os.ReadFile(filepath.Join(cfgDir, "viocr-path.txt")); err == nil {
			p := strings.TrimSpace(string(b))
			if p != "" {
				if st, err := os.Stat(p); err == nil && !st.IsDir() {
					return Info{Found: true, Path: p}
				}
			}
		}
	}
	for _, d := range dirs {
		for _, name := range Candidates {
			p := filepath.Join(d, name)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return Info{Found: true, Path: p}
			}
		}
	}
	if p, err := exec.LookPath("viocr"); err == nil {
		return Info{Found: true, Path: p}
	}
	return Info{Found: false}
}

// SavePath ghi đường dẫn viocr do người dùng chọn vào cfgDir (tồn tại lâu).
func SavePath(cfgDir, exePath string) error {
	if cfgDir == "" {
		return fmt.Errorf("không xác định được thư mục cấu hình")
	}
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(cfgDir, "viocr-path.txt"), []byte(exePath), 0o644)
}

// Version chạy `viocr --version` (rất nhanh, không cần model) để hiển thị.
func Version(ctx context.Context, exe string) string {
	c, cancel := context.WithTimeout(ctx, 10e9) // 10s
	defer cancel()
	out, err := exec.CommandContext(c, exe, "--version").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// BuildArgs tạo tham số dòng lệnh viocr: --json --quiet, thêm --docx khi cần
// xuất Word, cuối cùng là danh sách ảnh trang. Tách riêng để unit test được
// hợp đồng giao tiếp với viocr.
func BuildArgs(images []string, docxPath string) []string {
	args := []string{"--json", "--quiet"}
	if docxPath != "" {
		args = append(args, "--docx", docxPath)
	}
	return append(args, images...)
}

// Run gọi viocr OCR một loạt ảnh trang; onPage(i, n) gọi sau mỗi ảnh xong
// (n là tổng số ảnh truyền vào). Trả kết quả theo đúng thứ tự ảnh vào.
// stdout được đọc TRỰC TIẾP theo dòng nên progress là real-time.
//
// docxPath khác rỗng → truyền thêm cờ --docx để viocr tự viết file Word từ
// kết quả OCR (đoạn văn theo dòng đọc, ngắt trang giữa các trang) — dùng cho
// tính năng "Xuất Word sau khi OCR" ở Bước 1.1.
func Run(ctx context.Context, exe string, images []string, docxPath string, onPage func(i, n int)) ([]PageResult, error) {
	if len(images) == 0 {
		return nil, fmt.Errorf("không có ảnh trang nào để OCR")
	}
	args := BuildArgs(images, docxPath)
	cmd := exec.CommandContext(ctx, exe, args...)
	// Stdin = nil (/dev/null): viocr pauseIfInteractive sẽ thoát ngay thay vì
	// chờ Enter — bridges không có console tương tác.
	cmd.Stdin = nil
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("không chạy được %s: %w", filepath.Base(exe), err)
	}
	pages, perr := parseNDJSON(stdout, len(images), onPage)
	if perr != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, perr
	}
	if err := cmd.Wait(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		// viocr OCR được một phần vẫn thoát 1 — trả phần đã đọc kèm cảnh báo.
		if len(pages) > 0 {
			return pages, fmt.Errorf("viocr thoát sớm sau %d/%d ảnh: %s", len(pages), len(images), lastLine(msg))
		}
		return nil, fmt.Errorf("viocr lỗi: %s", lastLine(msg))
	}
	return pages, nil
}

// parseNDJSON đọc stdout của viocr: mỗi ảnh 1 dòng JSON. Lỗi parse 1 dòng
// không làm chết cả lô — bỏ dòng đó (ảnh lỗi đã được viocr ghi stderr).
func parseNDJSON(r io.Reader, total int, onPage func(i, n int)) ([]PageResult, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 8*1024*1024) // dòng JSON có thể rất lớn
	var out []PageResult
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] != '{' {
			continue
		}
		var p PageResult
		if err := json.Unmarshal([]byte(line), &p); err != nil {
			continue
		}
		if p.Lines == nil {
			p.Lines = []string{}
		}
		out = append(out, p)
		if onPage != nil {
			onPage(len(out), total)
		}
	}
	return out, sc.Err()
}

func lastLine(s string) string {
	// Lấy dòng lỗi meaningful cuối cùng — bỏ prompt "Nhấn Enter để thoát..."
	// mà viocr chỉ in khi chạy trong console tương tác.
	lines := strings.Split(strings.TrimSpace(s), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		ln := strings.TrimSpace(lines[i])
		if ln != "" && !strings.Contains(ln, "Nhấn Enter để thoát") {
			return ln
		}
	}
	return ""
}

// JoinText ghép text các trang thành văn bản tài liệu: trang cách nhau bằng
// dòng trống kép (giống cách pdf.ReadDocument nối trang của VKST).
func JoinText(pages []PageResult) string {
	var sb strings.Builder
	for _, p := range pages {
		txt := strings.TrimSpace(strings.Join(p.Lines, "\n"))
		if txt == "" {
			continue
		}
		sb.WriteString(txt)
		sb.WriteString("\n\n")
	}
	return strings.TrimSpace(sb.String())
}
