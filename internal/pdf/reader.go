// Package pdf đọc và bóc tách văn bản từ file PDF thuần Go (không CGO),
// kèm cơ chế phát hiện PDF dạng ảnh scan (không có lớp văn bản).
package pdf

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/ledongthuc/pdf"
)

// Document mô tả kết quả đọc một file PDF.
type Document struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	NumPages  int    `json:"numPages"`
	TextLen   int    `json:"textLen"` // số ký tự văn bản trích được
	IsScanned bool   `json:"isScanned"`
	Text      string `json:"text"`
	Err       string `json:"err"` // lỗi hoặc cảnh báo (ví dụ PDF scan)
}

// ngưỡng cảnh báo PDF scan: trung bình dưới ~30 ký tự có thể bóc tách mỗi trang
// thì gần như chắc chắn là file ảnh scan không có text layer.
const scannedCharsPerPage = 30

// ReadDocument mở file PDF, trích toàn bộ văn bản theo từng trang.
// Một trang lỗi/vô nội dung sẽ bị bỏ qua thay vì làm hỏng cả file.
// Hàm này không panic: mọi lỗi runtime của thư viện đọc PDF được giữ lại
// trong Document.Err để UI hiển thị cảnh báo.
func ReadDocument(path string) (doc *Document) {
	doc = &Document{Path: path, Name: filepath.Base(path)}

	f, r, err := pdf.Open(path)
	if err != nil {
		doc.Err = fmt.Sprintf("không mở được file PDF: %v", err)
		return doc
	}
	defer func() { _ = f.Close() }()

	n := r.NumPage()
	doc.NumPages = n

	var sb strings.Builder
	for i := 1; i <= n; i++ {
		txt := readPage(r, i)
		if txt != "" {
			sb.WriteString(txt)
			sb.WriteString("\n\n")
		}
	}

	doc.Text = normalizeText(sb.String())
	doc.TextLen = utf8.RuneCountInString(doc.Text)
	if n > 0 && doc.TextLen < scannedCharsPerPage*n {
		doc.IsScanned = true
		doc.Err = "PDF có vẻ là file ẢNH SCAN (không có lớp văn bản) — AI không thể đọc nội dung. Hãy dùng phần mềm OCR để nhận dạng chữ trước khi trích xuất."
	}
	return doc
}

// readPage đọc 1 trang, chống panic từ thư viện PDF với file hỏng.
func readPage(r *pdf.Reader, num int) (out string) {
	defer func() {
		if rec := recover(); rec != nil {
			out = ""
		}
	}()
	p := r.Page(num)
	if p.V.IsNull() {
		return ""
	}
	if p.V.Key("Contents").Kind() == pdf.Null {
		return ""
	}
	txt, err := p.GetPlainText(nil)
	if err != nil {
		return ""
	}
	return txt
}

// normalizeText làm sạch văn bản trích xuất: chuẩn hoá xuống dòng, gộp khoảng trắng.
func normalizeText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")

	var b strings.Builder
	prevSpace := false
	for _, r := range s {
		if r == ' ' || r == '\t' || r == '\u00a0' {
			if prevSpace {
				continue
			}
			b.WriteRune(' ')
			prevSpace = true
			continue
		}
		b.WriteRune(r)
		prevSpace = false
	}
	out := b.String()
	for strings.Contains(out, "\n\n\n") {
		out = strings.ReplaceAll(out, "\n\n\n", "\n\n")
	}
	return strings.TrimSpace(out)
}
