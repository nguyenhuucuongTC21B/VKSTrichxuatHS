package docx

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeTestZip ghi một file .docx tối giản phục vụ test vòng đời Load->Scan->Replace->SaveAs.
func writeTestZip(path string, docXML string) {
	f, _ := os.Create(path)
	defer func() { _ = f.Close() }()
	zw := zip.NewWriter(f)
	w, _ := zw.Create("[Content_Types].xml")
	_, _ = w.Write([]byte(`<?xml version="1.0"?>`))
	w2, _ := zw.Create("word/document.xml")
	_, _ = w2.Write([]byte(docXML))
	_ = zw.Close()
}

// replaceParagraph qua Replace() trên XML mô phỏng Word thật.
func TestReplacePlaceholderInOneRun(t *testing.T) {
	xml := `<w:p><w:pPr><w:jc w:val="both"/></w:pPr>` +
		`<w:r><w:rPr><w:b/></w:rPr><w:t xml:space="preserve">Tổng kinh phí: {{kinh_phi}} đồng.</w:t></w:r></w:p>`
	out, n := Replace(xml, map[string]string{"kinh_phi": "12.500.000.000"})
	if n != 1 {
		t.Fatalf("mong đợi thay 1 thẻ, được %d", n)
	}
	if !strings.Contains(out, "Tổng kinh phí: 12.500.000.000 đồng.") {
		t.Fatalf("không thấy nội dung thay thế: %s", out)
	}
	// giữ nguyên định dạng đậm (w:rPr vẫn nằm trước w:t)
	if !strings.Contains(out, "<w:rPr><w:b/></w:rPr>") {
		t.Fatalf("mất định dạng run: %s", out)
	}
}

// Placeholder bị Word cắt thành nhiều run — phải gộp và thay vào run đầu.
func TestReplacePlaceholderAcrossRuns(t *testing.T) {
	xml := `<w:p><w:r><w:rPr><w:i/></w:rPr><w:t>Đề xuất: {{noi</w:t></w:r>` +
		`<w:r><w:t>_dung}}</w:t></w:r></w:p>`
	out, n := Replace(xml, map[string]string{"noi_dung": "mở rộng nhà kho"})
	if n != 1 {
		t.Fatalf("mong đợi thay 1 thẻ, được %d", n)
	}
	if !strings.Contains(out, "Đề xuất: mở rộng nhà kho") {
		t.Fatalf("thay qua nhiều run thất bại: %s", out)
	}
	if !strings.Contains(out, "<w:rPr><w:i/></w:rPr>") {
		t.Fatalf("mất định dạng run đầu: %s", out)
	}
}

// Giá trị nhiều dòng -> <w:br/>; ký tự đặc biệt -> escape.
func TestReplaceMultilineAndEscaping(t *testing.T) {
	xml := `<w:p><w:t>{{mo_ta}}</w:t></w:p>`
	out, _ := Replace(xml, map[string]string{"mo_ta": "Hàng A&B\nHàng <C>"})
	if !strings.Contains(out, "Hàng A&amp;B<w:br/>Hàng &lt;C&gt;") {
		t.Fatalf("escape/xuống dòng sai: %s", out)
	}
}

// Thẻ không có giá trị tương ứng giữ nguyên.
func TestMissingValueKept(t *testing.T) {
	xml := `<w:p><w:t>Xin gửi {{kinh_phi}} và {{so_hieu}}</w:t></w:p>`
	out, n := Replace(xml, map[string]string{"so_hieu": "25/TTr-UBND"})
	if n != 1 {
		t.Fatalf("mong đợi thay 1 thẻ, được %d", n)
	}
	if !strings.Contains(out, "{{kinh_phi}}") {
		t.Fatalf("thẻ thiếu giá trị bị mất: %s", out)
	}
	if !strings.Contains(out, "25/TTr-UBND") {
		t.Fatalf("thẻ có giá trị không được thay: %s", out)
	}
}

// Nhiều placeholder trong cùng 1 run.
func TestTwoPlaceholdersOneRun(t *testing.T) {
	xml := `<w:p><w:t>{{a}} và {{b}}</w:t></w:p>`
	out, n := Replace(xml, map[string]string{"a": "1", "b": "2"})
	if n != 2 || !strings.Contains(out, "1 và 2") {
		t.Fatalf("n=%d out=%s", n, out)
	}
}

// Quá trình Load -> Scan -> Replace -> SaveAs trên file .docx thật.
func TestFullTemplateCycle(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "mau.docx")
	dst := filepath.Join(dir, "ket-qua.docx")

	writeTestZip(src, `<w:document><w:body>`+
		`<w:p><w:t>Số: {{so_hieu}}</w:t></w:p>`+
		`<w:p><w:t>Đề xuất: {{noi_dung_de_xuat}}</w:t></w:p>`+
		`</w:body></w:document>`)

	tpl, err := Load(src)
	if err != nil {
		t.Fatalf("Load lỗi: %v", err)
	}
	vars := tpl.Scan()
	if len(vars) != 2 {
		t.Fatalf("mong đợi 2 biến, được %d: %+v", len(vars), vars)
	}
	if vars[0].Name != "so_hieu" || vars[1].Name != "noi_dung_de_xuat" {
		t.Fatalf("tên biến sai: %+v", vars)
	}
	if vars[0].Context == "" {
		t.Fatalf("ngữ cảnh trống")
	}

	total, err := ProcessTemplate(src, dst, map[string]string{
		"so_hieu":          "12/TTr-BQL",
		"noi_dung_de_xuat": "sửa chữa trụ sở",
	})
	if err != nil {
		t.Fatalf("ProcessTemplate lỗi: %v", err)
	}
	if total != 2 {
		t.Fatalf("mong đợi thay 2 thẻ, được %d", total)
	}

	tpl2, err := Load(dst)
	if err != nil {
		t.Fatalf("Load file kết quả lỗi: %v", err)
	}
	docXML := string(tpl2.entries["word/document.xml"])
	if !strings.Contains(docXML, "12/TTr-BQL") || !strings.Contains(docXML, "sửa chữa trụ sở") {
		t.Fatalf("file kết quả không chứa nội dung: %s", docXML)
	}
	if strings.Contains(docXML, "{{") {
		t.Fatalf("còn sót thẻ giữ chỗ: %s", docXML)
	}
}
