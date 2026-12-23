package docx

import (
	"path/filepath"
	"strings"
	"testing"
)

// merge_test.go — hồ sơ gộp Word từ nhiều file OCR (v1.1.4): 2 phần, tiêu đề
// in đậm "Phần n — tên file", ngắt trang giữa các phần, nội dung trích ra
// khớp, hậu kiểm của chính VKST đọc được file.

func TestWriteMergedDocxBasic(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "HoSo-OCR-gop.docx")
	sections := []Section{
		{Name: "ho-so-01.pdf", Pages: [][]string{{"ỦY BAN NHÂN DÂN QUẬN HOÀN KIẾM", "Tờ trình số 25/TTr"}, {"Trang 2 hồ sơ 01"}}},
		{Name: "ho-so-02.pdf", Pages: [][]string{{"Quyết định số 12/QĐ", "Tổng kinh phí 12.500.000 đồng"}}},
	}
	out, err := WriteMergedDocx(sections, p)
	if err != nil {
		t.Fatalf("lỗi: %v", err)
	}
	if out != p {
		t.Fatalf("sai đường dẫn: %v", out)
	}

	// Hậu kiểm sản phẩm của chính VKST phải đọc được.
	if err := VerifySanity(p); err != nil {
		t.Fatalf("VerifySanity: %v", err)
	}
	left, err := VerifyDocxOutput(p)
	if err != nil {
		t.Fatalf("VerifyDocxOutput: %v", err)
	}
	if len(left) != 0 {
		t.Fatalf("hồ sơ gộp không được chứa biến giữ chỗ: %v", left)
	}

	tpl, _ := Load(p)
	doc := string(tpl.entries["word/document.xml"])
	// 2 tiêu đề phần in đậm, đúng thứ tự.
	if !strings.Contains(doc, "Phần 1 — ho-so-01.pdf") || !strings.Contains(doc, "Phần 2 — ho-so-02.pdf") {
		t.Fatalf("thiếu tiêu đề phần: %v", []string{"Phần 1", "Phần 2"})
	}
	if strings.Count(doc, `<w:b/>`) < 2 {
		t.Fatalf("tiêu đề phần phải in đậm")
	}
	// Ngắt trang: 1 (giữa 2 phần) + 1 (giữa 2 trang hồ sơ 01) = 2.
	if got := strings.Count(doc, `<w:br w:type="page"/>`); got != 2 {
		t.Fatalf("mong đợi 2 ngắt trang, được %d", got)
	}
	// Nội dung 2 phần đều giữ nguyên.
	for _, want := range []string{"ỦY BAN NHÂN DÂN QUẬN HOÀN KIẾM", "Tờ trình số 25/TTr", "Trang 2 hồ sơ 01", "Quyết định số 12/QĐ", "Tổng kinh phí 12.500.000 đồng"} {
		if !strings.Contains(doc, want) {
			t.Fatalf("mất nội dung: %q", want)
		}
	}
}

// Một phần có tên rỗng → không sinh tiêu đề, phần còn lại vẫn đánh số đúng.
func TestWriteMergedDocxSkipsEmptyNames(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "gop.docx")
	sections := []Section{
		{Name: "", Pages: [][]string{{"không tiêu đề"}}},
		{Name: "file-b.pdf", Pages: [][]string{{"nội dung b"}}},
	}
	if _, err := WriteMergedDocx(sections, p); err != nil {
		t.Fatalf("lỗi: %v", err)
	}
	tpl, _ := Load(p)
	doc := string(tpl.entries["word/document.xml"])
	// Chỉ có đúng 1 tiêu đề cho phần có tên; phần tên rỗng không tiêu đề,
	// và phần sau vẫn được đánh số liên tục "Phần 1 — file-b.pdf".
	if strings.Count(doc, "Phần ") != 1 || !strings.Contains(doc, "Phần 1 — file-b.pdf") {
		t.Fatalf("mong đợi đúng 1 tiêu đề 'Phần 1 — file-b.pdf', document.xml chứa %d tiêu đề", strings.Count(doc, "Phần "))
	}
}

// Không có phần nào / toàn nội dung rỗng → lỗi thân thiện.
func TestWriteMergedDocxEmpty(t *testing.T) {
	dir := t.TempDir()
	if _, err := WriteMergedDocx(nil, filepath.Join(dir, "a.docx")); err == nil {
		t.Fatalf("phải lỗi khi không có phần")
	}
	_, err := WriteMergedDocx([]Section{{Name: "x.pdf", Pages: [][]string{{"", ""}}}}, filepath.Join(dir, "b.docx"))
	if err == nil || !strings.Contains(err.Error(), "trống") {
		t.Fatalf("phải lỗi khi toàn nội dung rống, được: %v", err)
	}
}
