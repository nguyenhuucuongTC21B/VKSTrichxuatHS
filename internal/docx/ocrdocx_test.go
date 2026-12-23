package docx

import (
	"path/filepath"
	"strings"
	"testing"
)

// ocrdocx_test.go — file Word sinh từ nội dung OCR phải: mở được (VerifySanity),
// sạch biến giữ chỗ (VerifyDocxOutput), giữ đúng dấu tiếng Việt, escape XML
// đúng, ngắt trang đúng số trang, và text trích ra (paraRe/runTexts) khớp
// với nội dung đã ghi — tức là hậu kiểm của chính VKST phải "đọc" được nó.

func TestWritePlainDocxBasic(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "ho-so-01-ocr.docx")
	pages := [][]string{
		{"ỦY BAN NHÂN DÂN QUẬN HOÀN KIẾM", "TỜ TRÌNH", "", "Số: 25/TTr — Tổng kinh phí 12.500.000 đồng"},
		{"Trang 2: nội dung & <tham chiếu> tiếp theo"},
	}
	out, err := WritePlainDocx(pages, p)
	if err != nil {
		t.Fatalf("lỗi: %v", err)
	}
	if out != p {
		t.Fatalf("sai đường dẫn trả về: %v", out)
	}

	// 1) Hậu kiểm sản phẩm của chính VKST phải đọc được file này.
	if err := VerifySanity(p); err != nil {
		t.Fatalf("VerifySanity: %v", err)
	}
	left, err := VerifyDocxOutput(p)
	if err != nil {
		t.Fatalf("VerifyDocxOutput: %v", err)
	}
	if len(left) != 0 {
		t.Fatalf("file Word OCR không được chứa biến giữ chỗ: %v", left)
	}

	// 2) Nội dung + escape XML + ngắt trang.
	tpl, err := Load(p)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	doc := string(tpl.entries["word/document.xml"])
	if !strings.Contains(doc, "ỦY BAN NHÂN DÂN QUẬN HOÀN KIẾM") {
		t.Fatalf("mất nội dung tiếng Việt có dấu")
	}
	if !strings.Contains(doc, "&amp; &lt;tham chiếu&gt;") {
		t.Fatalf("escape XML sai — document.xml không chứa chuỗi đã escape")
	}
	if got := strings.Count(doc, `<w:br w:type="page"/>`); got != 1 {
		t.Fatalf("mong đợi 1 ngắt trang (2 trang), được %d", got)
	}

	// 3) Trích text theo đoạn (cùng quy ước hậu kiểm) phải khớp dòng gốc.
	var texts []string
	for _, para := range paraRe.FindAllString(doc, -1) {
		var b strings.Builder
		for _, seg := range runTexts(para) {
			b.WriteString(seg)
		}
		if s := b.String(); s != "" {
			texts = append(texts, s)
		}
	}
	want := []string{
		"ỦY BAN NHÂN DÂN QUẬN HOÀN KIẾM",
		"TỜ TRÌNH",
		"Số: 25/TTr — Tổng kinh phí 12.500.000 đồng",
		"Trang 2: nội dung & <tham chiếu> tiếp theo",
	}
	if strings.Join(texts, "|") != strings.Join(want, "|") {
		t.Fatalf("text trích ra sai:\n got: %v\nwant: %v", texts, want)
	}
}

// Toàn bộ nội dung rỗng → lỗi thân thiện, không ghi file rác.
func TestWritePlainDocxEmpty(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "rong.docx")
	_, err := WritePlainDocx([][]string{{"", ""}, {}}, p)
	if err == nil || !strings.Contains(err.Error(), "nội dung OCR trống") {
		t.Fatalf("mong đợi lỗi 'nội dung OCR trống', được: %v", err)
	}
}

// Font/cỡ chữ cố định Times New Roman 13pt phải có trong từng run.
func TestWritePlainDocxFontSpec(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "font.docx")
	if _, err := WritePlainDocx([][]string{{"dòng thử nghiệm"}}, p); err != nil {
		t.Fatalf("lỗi: %v", err)
	}
	tpl, _ := Load(p)
	doc := string(tpl.entries["word/document.xml"])
	if !strings.Contains(doc, `w:ascii="Times New Roman"`) || !strings.Contains(doc, `<w:sz w:val="26"/>`) {
		t.Fatalf("thiếu định dạng Times New Roman 13pt")
	}
	if !strings.Contains(doc, `w:left="1701"`) || !strings.Contains(doc, `w:right="850"`) {
		t.Fatalf("thiếu lề Nghị định 30 (trái 3cm, phải 1,5cm)")
	}
}
