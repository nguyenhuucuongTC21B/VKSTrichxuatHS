package docx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSampleRoundTrip chạy vòng đời thực tế trên file mẫu samples/mau-to-trinh.docx
// đóng gói cùng dự án: Load -> Scan -> Replace -> SaveAs -> kiểm tra kết quả.
func TestSampleRoundTrip(t *testing.T) {
	src := filepath.Join("..", "..", "samples", "mau-to-trinh.docx")
	if _, err := os.Stat(src); err != nil {
		t.Skipf("không tìm thấy file mẫu: %v", err)
	}

	tpl, err := Load(src)
	if err != nil {
		t.Fatalf("Load mẫu lỗi: %v", err)
	}
	vars := tpl.Scan()
	if len(vars) < 15 {
		t.Fatalf("mẫu phải có >=15 biến, được %d: %+v", len(vars), vars)
	}
	names := map[string]bool{}
	for _, v := range vars {
		names[v.Name] = true
	}
	for _, want := range []string{"can_cu_phap_ly", "noi_dung_de_xuat", "nhan_xet_danh_gia", "kinh_phi", "nguoi_ky"} {
		if !names[want] {
			t.Fatalf("thiếu biến %s trong mẫu", want)
		}
	}

	dst := filepath.Join(t.TempDir(), "ket-qua.docx")
	values := map[string]string{
		"can_cu_phap_ly":       "Quyết định số 123/QĐ-UBND ngày 15/6/2026",
		"noi_dung_de_xuat":     "sửa chữa nhà làm việc & cải tạo điện\n(hai dòng kiểm tra xuống dòng)",
		"kinh_phi":             "12.500.000.000 đồng",
		"nguoi_ky":             "Nguyễn Văn A",
		"bien_khong_co_giatri": "",
	}
	total, err := ProcessTemplate(src, dst, values)
	if err != nil {
		t.Fatalf("ProcessTemplate lỗi: %v", err)
	}
	// các biến có giá trị: can_cu_phap_ly(1) + noi_dung_de_xuat(1) + kinh_phi(1) + nguoi_ky(1)
	if total != 4 {
		t.Fatalf("mong đợi thay 4 thẻ, được %d", total)
	}

	tpl2, err := Load(dst)
	if err != nil {
		t.Fatalf("Load kết quả lỗi: %v", err)
	}
	doc := string(tpl2.entries["word/document.xml"])
	for _, want := range []string{
		"Quyết định số 123/QĐ-UBND ngày 15/6/2026",
		"sửa chữa nhà làm việc &amp; cải tạo điện",
		"<w:br/>",
		"12.500.000.000 đồng",
		"Nguyễn Văn A",
	} {
		if !strings.Contains(doc, want) {
			t.Fatalf("không thấy %q trong kết quả", want)
		}
	}
	// biến không có giá trị vẫn giữ nguyên
	if !strings.Contains(doc, "{{nhan_xet_danh_gia}}") {
		t.Fatalf("biến chưa có giá trị bị mất")
	}
}
