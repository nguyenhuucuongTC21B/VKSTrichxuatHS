package docx

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestReplaceExGosDoanDung: đoạn chỉ chứa biến đã xóa phải được gỡ hẳn,
// các biến còn lại vẫn được thay thế bình thường.
func TestReplaceExRemovesDeletedStandaloneParagraph(t *testing.T) {
	xml := `<w:body>` +
		`<w:p><w:t>Kính gửi: {{noi_nhan}}</w:t></w:p>` +
		`<w:p><w:t>{{ngay_ban_hanh}}</w:t></w:p>` +
		`<w:p><w:t>Số: {{so_hieu}}</w:t></w:p>` +
		`</w:body>`
	out, n := ReplaceEx(xml,
		map[string]string{"noi_nhan": "Ủy ban nhân dân", "so_hieu": "25/TTr"},
		map[string]bool{"ngay_ban_hanh": true})
	if n != 2 {
		t.Fatalf("mong đợi thay 2 thẻ, được %d", n)
	}
	if strings.Contains(out, "{{ngay_ban_hanh}}") || strings.Contains(out, "ngay_ban_hanh") {
		t.Fatalf("biến đã xóa còn sót: %s", out)
	}
	remaining := strings.Count(out, "<w:p>")
	if remaining != 2 {
		t.Fatalf("mong đợi còn 2 đoạn, được %d: %s", remaining, out)
	}
	if !strings.Contains(out, "Kính gửi: Ủy ban nhân dân") || !strings.Contains(out, "Số: 25/TTr") {
		t.Fatalf("mất nội dung các đoạn giữ lại: %s", out)
	}
}

// Biến đã xóa nằm giữa nội dung khác -> chỉ thay bằng chuỗi rỗng, đoạn được giữ.
func TestReplaceExBlankInsideMixedParagraph(t *testing.T) {
	xml := `<w:body><w:p><w:t>Hà Nội, ngày {{ngay}} tháng {{thang}} năm {{nam}}</w:t></w:p></w:body>`
	out, n := ReplaceEx(xml, map[string]string{"thang": "12"}, map[string]bool{"nam": true, "ngay": true})
	if n != 3 {
		t.Fatalf("mong đợi thay 3 thẻ, được %d", n)
	}
	if !strings.Contains(out, "Hà Nội, ngày  tháng 12 năm ") {
		t.Fatalf("đoạn ghép sai: %s", out)
	}
	if strings.Contains(out, "{{") {
		t.Fatalf("còn sót thẻ: %s", out)
	}
}

// Biến đã xóa trong ô bảng -> đoạn trong ô phải được GIỮ (ô bảng phải có ít nhất 1 đoạn).
func TestReplaceExKeepsParagraphInsideTableCell(t *testing.T) {
	xml := `<w:body><w:tbl><w:tr><w:tc>` +
		`<w:p><w:t>{{ghi_chu}}</w:t></w:p>` +
		`</w:tc></w:tr></w:tbl></w:body>`
	out, n := ReplaceEx(xml, nil, map[string]bool{"ghi_chu": true})
	if n != 1 {
		t.Fatalf("mong đợi thay 1 thẻ, được %d", n)
	}
	if strings.Count(out, "<w:p>") != 1 {
		t.Fatalf("đoạn trong ô bảng bị gỡ, phá cấu trúc ô: %s", out)
	}
	if strings.Contains(out, "{{ghi_chu}}") {
		t.Fatalf("thẻ không được thay: %s", out)
	}
}

// Đoạn chứa ảnh (w:drawing) dù trống text sau thay vẫn phải giữ nguyên.
func TestReplaceExKeepsParagraphWithDrawing(t *testing.T) {
	xml := `<w:body>` +
		`<w:p><w:r><w:drawing><wp:anchor/></w:drawing></w:r><w:r><w:t>{{logo_text}}</w:t></w:r></w:p>` +
		`</w:body>`
	out, _ := ReplaceEx(xml, nil, map[string]bool{"logo_text": true})
	if !strings.Contains(out, "<w:drawing") {
		t.Fatalf("mất ảnh trong đoạn: %s", out)
	}
	if strings.Count(out, "<w:p>") != 1 {
		t.Fatalf("đoạn chứa ảnh bị gỡ: %s", out)
	}
}

// ProcessTemplateEx vòng đời đầy đủ: xóa biến + thay giá trị + lưu file .docx.
func TestProcessTemplateExFullCycle(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "mau.docx")
	dst := filepath.Join(dir, "ket-qua.docx")
	writeTestZip(src, `<w:document><w:body>`+
		`<w:p><w:t>Số: {{so_hieu}}</w:t></w:p>`+
		`<w:p><w:t>{{thu_bat_buoc}}</w:t></w:p>`+
		`<w:p><w:t>Đề xuất: {{noi_dung}}</w:t></w:p>`+
		`</w:body></w:document>`)

	total, err := ProcessTemplateEx(src, dst,
		map[string]string{"so_hieu": "12/TTr", "noi_dung": "sửa trụ sở"},
		map[string]bool{"thu_bat_buoc": true})
	if err != nil {
		t.Fatalf("ProcessTemplateEx lỗi: %v", err)
	}
	if total != 2 {
		t.Fatalf("mong đợi thay 2 thẻ, được %d", total)
	}
	tpl2, err := Load(dst)
	if err != nil {
		t.Fatalf("Load file kết quả lỗi: %v", err)
	}
	docXML := string(tpl2.entries["word/document.xml"])
	if strings.Contains(docXML, "{{") {
		t.Fatalf("còn sót thẻ giữ chỗ: %s", docXML)
	}
	if strings.Contains(docXML, "thu_bat_buoc") {
		t.Fatalf("biến đã xóa còn sót: %s", docXML)
	}
	if !strings.Contains(docXML, "12/TTr") || !strings.Contains(docXML, "sửa trụ sở") {
		t.Fatalf("mất nội dung: %s", docXML)
	}
	if strings.Count(docXML, "<w:p>") != 2 {
		t.Fatalf("mong đợi còn 2 đoạn, được: %s", docXML)
	}
}

// Preview: cấu trúc khối, canh lề, đậm, cỡ chữ, bảng, khổ giấy/lề trang.
func TestPreviewStructure(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "mau.docx")
	writeTestZip(src, `<w:document><w:body>`+
		`<w:p><w:pPr><w:jc w:val="center"/></w:pPr>`+
		`<w:r><w:rPr><w:b/><w:sz w:val="28"/><w:rFonts w:ascii="Times New Roman"/></w:rPr><w:t>TÊN ĐƠN VỊ</w:t></w:r></w:p>`+
		`<w:p><w:r><w:t>Ngày {{ngay}} tháng {{thang}}</w:t></w:r></w:p>`+
		`<w:tbl><w:tr>`+
		`<w:tc><w:p><w:t>{{tieu_de}}</w:t></w:p></w:tc>`+
		`<w:tc><w:p><w:t>Số tiền</w:t></w:p></w:tc>`+
		`</w:tr></w:tbl>`+
		`<w:sectPr><w:pgSz w:w="11906" w:h="16838"/>`+
		`<w:pgMar w:top="1134" w:right="1134" w:bottom="1134" w:left="1418"/></w:sectPr>`+
		`</w:body></w:document>`)

	tpl, err := Load(src)
	if err != nil {
		t.Fatalf("Load lỗi: %v", err)
	}
	pv := tpl.Preview()
	if len(pv.Blocks) != 3 {
		t.Fatalf("mong đợi 3 khối, được %d: %+v", len(pv.Blocks), pv.Blocks)
	}

	p1 := pv.Blocks[0].Para
	if pv.Blocks[0].Type != "p" || p1.Align != "center" || !p1.Bold || p1.Size != 14 || p1.Font != "Times New Roman" {
		t.Fatalf("định dạng đoạn 1 sai: %+v", p1)
	}
	p2 := pv.Blocks[1].Para
	if p2.Bold || p2.Align != "left" || p2.Size != 0 {
		t.Fatalf("định dạng đoạn 2 sai: %+v", p2)
	}
	tb := pv.Blocks[2]
	if tb.Type != "table" || len(tb.Rows) != 1 || len(tb.Rows[0]) != 2 {
		t.Fatalf("bảng sai: %+v", tb.Rows)
	}
	if tb.Rows[0][0].Paras[0].Text != "{{tieu_de}}" || tb.Rows[0][1].Paras[0].Text != "Số tiền" {
		t.Fatalf("nội dung ô sai: %+v", tb.Rows[0])
	}

	if pv.PageW != 21.0 || pv.PageH != 29.7 {
		t.Fatalf("khổ giấy sai: %v x %v", pv.PageW, pv.PageH)
	}
	if pv.MarginT != 2.0 || pv.MarginR != 2.0 || pv.MarginB != 2.0 || pv.MarginL != 2.5 {
		t.Fatalf("lề sai: %+v", pv)
	}
	if pv.NumPH != 3 {
		t.Fatalf("mong đợi 3 thẻ giữ chỗ, được %d", pv.NumPH)
	}
}

// Preview: xuống dòng w:br và tab w:tab trong đoạn.
func TestPreviewTextTokens(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "mau.docx")
	writeTestZip(src, `<w:document><w:body>`+
		`<w:p><w:t>Dòng 1</w:t><w:br/><w:t>Dòng 2</w:t><w:tab/><w:t>Hết</w:t></w:p>`+
		`</w:body></w:document>`)
	tpl, _ := Load(src)
	pv := tpl.Preview()
	if len(pv.Blocks) != 1 {
		t.Fatalf("mong đợi 1 khối, được %d", len(pv.Blocks))
	}
	got := pv.Blocks[0].Para.Text
	if got != "Dòng 1\nDòng 2\tHết" {
		t.Fatalf("text sai: %q", got)
	}
}
