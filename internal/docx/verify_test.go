package docx

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// mkZip tạo file zip nhiều entry (dùng để dựng .docx có header/footer).
func mkZip(path string, files map[string]string) (string, error) {
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	zw := zip.NewWriter(f)
	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			return "", err
		}
		if _, err := w.Write([]byte(data)); err != nil {
			return "", err
		}
	}
	return path, zw.Close()
}

// writeRawFile ghi đè file với nội dung bất kỳ (không phải zip).
func writeRawFile(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o644)
}

// verify_test.go — hậu kiểm sản phẩm: VerifyDocxOutput phải báo đúng danh sách
// biến còn sót trong file .docx đã xuất, bao gồm cả biến tách nhiều run.
// Nguyên tắc đối chiếu: cùng cách ghép text theo đoạn như engine thay thế,
// nên biến ReplaceEx xử lý được thì hậu kiểm cũng thấy, và ngược lại.

// File xuất sạch (mọi biến đã thay/xóa) → danh sách sót phải rỗng.
func TestVerifyCleanOutput(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "sach.docx")
	writeTestZip(p, `<w:document><w:body>`+
		`<w:p><w:t>Số: 12/TTr</w:t></w:p>`+
		`<w:p><w:t>Kính gửi: Ủy ban nhân dân</w:t></w:p>`+
		`</w:body></w:document>`)
	left, err := VerifyDocxOutput(p)
	if err != nil {
		t.Fatalf("lỗi: %v", err)
	}
	if len(left) != 0 {
		t.Fatalf("file sạch nhưng báo sót %v", left)
	}
}

// Biến chưa điền (không trong values, không bị xóa) phải được phát hiện,
// chuẩn hoá tên và khử trùng lặp (biến xuất hiện 2 lần → chỉ báo 1).
func TestVerifyReportsLeftovers(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "con-sot.docx")
	writeTestZip(p, `<w:document><w:body>`+
		`<w:p><w:t>Số: {{ So_Hieu }}</w:t></w:p>`+ // có khoảng trắng + hoa/thường
		`<w:p><w:t>Đề xuất: {{noi_dung_de_xuat}}</w:t></w:p>`+
		`<w:tbl><w:tr><w:tc><w:p><w:t>{{so_hieu}}</w:t></w:p></w:tc></w:tr></w:tbl>`+
		`</w:body></w:document>`)
	left, err := VerifyDocxOutput(p)
	if err != nil {
		t.Fatalf("lỗi: %v", err)
	}
	if len(left) != 2 {
		t.Fatalf("mong đợi 2 biến sót, được %v", left)
	}
	if left[0] != "noi_dung_de_xuat" || left[1] != "so_hieu" {
		t.Fatalf("sai danh sách/sắp xếp: %v", left)
	}
}

// Biến tách nhiều run trong CÙNG đoạn ("{{ten_" + "bien}}") — engine thay
// được nên hậu kiểm cũng phải thấy.
func TestVerifyPlaceholderSplitAcrossRuns(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "tach-run.docx")
	writeTestZip(p, `<w:document><w:body>`+
		`<w:p><w:r><w:t>Kinh phí: {{kinh_</w:t></w:r>`+
		`<w:r><w:t>phi}} đồng</w:t></w:r></w:p>`+
		`</w:body></w:document>`)
	left, err := VerifyDocxOutput(p)
	if err != nil {
		t.Fatalf("lỗi: %v", err)
	}
	if len(left) != 1 || left[0] != "kinh_phi" {
		t.Fatalf("mong đợi [kinh_phi], được %v", left)
	}
}

// Header/footer cũng phải được quét (contentFileRe gồm header/footer/footnote).
func TestVerifyScansHeaderFooter(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "co-header.docx")
	f, err := mkZip(p, map[string]string{
		"word/document.xml":  `<w:document><w:body><w:p><w:t>Nội dung sạch</w:t></w:p></w:body></w:document>`,
		"word/header1.xml":   `<w:hdr><w:p><w:t>Trang {{so_trang}}</w:t></w:p></w:hdr>`,
		"word/footer1.xml":   `<w:ftr><w:p><w:t>{{don_vi}}</w:t></w:p></w:ftr>`,
	})
	if err != nil {
		t.Fatalf("tạo zip lỗi: %v", err)
	}
	_ = f
	left, err := VerifyDocxOutput(p)
	if err != nil {
		t.Fatalf("lỗi: %v", err)
	}
	if len(left) != 2 || left[0] != "don_vi" || left[1] != "so_trang" {
		t.Fatalf("mong đợi [don_vi so_trang], được %v", left)
	}
}

// "{{" cuối đoạn này nối "}}" đầu đoạn khác KHÔNG được báo — hậu kiểm phải
// khớp quy ước của engine (ghép theo đoạn), tránh báo cáo giả.
func TestVerifyNoFalsePositiveAcrossParagraphs(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "gia.docx")
	writeTestZip(p, `<w:document><w:body>`+
		`<w:p><w:t>Mở ngoặc {{</w:t></w:p>`+
		`<w:p><w:t>}} đóng ngoặc</w:t></w:p>`+
		`</w:body></w:document>`)
	left, err := VerifyDocxOutput(p)
	if err != nil {
		t.Fatalf("lỗi: %v", err)
	}
	if len(left) != 0 {
		t.Fatalf("báo giả khi placeholder vắt qua đoạn: %v", left)
	}
}

// File không phải .docx → lỗi thân thiện.
func TestVerifyRejectsNonDocx(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "sai.txt")
	if err := writeRawFile(p, "không phải zip"); err != nil {
		t.Fatalf("ghi file lỗi: %v", err)
	}
	_, err := VerifyDocxOutput(p)
	if err == nil || !strings.Contains(err.Error(), "không mở được file .docx") {
		t.Fatalf("mong đợi lỗi 'không mở được file .docx', được: %v", err)
	}
}

// VerifySanity: .docx hợp lệ không lỗi; file thiếu document.xml bị chặn.
func TestVerifySanity(t *testing.T) {
	dir := t.TempDir()
	ok := filepath.Join(dir, "ok.docx")
	writeTestZip(ok, `<w:document><w:body/></w:document>`)
	if err := VerifySanity(ok); err != nil {
		t.Fatalf("file hợp lệ bị chặn: %v", err)
	}
	bad := filepath.Join(dir, "thieu.docx")
	if _, err := mkZip(bad, map[string]string{
		"word/header1.xml": `<w:hdr/>`,
	}); err != nil {
		t.Fatalf("tạo zip lỗi: %v", err)
	}
	if err := VerifySanity(bad); err == nil {
		t.Fatalf("file thiếu document.xml phải bị chặn")
	}
}
