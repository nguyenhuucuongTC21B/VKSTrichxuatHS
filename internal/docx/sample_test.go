package docx

import (
	"path/filepath"
	"strings"
	"testing"
)

// Integration test trên mẫu thật samples/mau-to-trinh.docx (~43 biến).
// Bỏ qua nếu file mẫu không có trong repo.
func TestSampleMauToTrinhPreviewAndDelete(t *testing.T) {
	src := filepath.Join("..", "..", "samples", "mau-to-trinh.docx")
	tpl, err := Load(src)
	if err != nil {
		t.Skipf("không có mẫu thật để test: %v", err)
	}

	vars := tpl.Scan()
	if len(vars) < 5 {
		t.Fatalf("mẫu thật phải có nhiều biến, được %d: %+v", len(vars), vars)
	}

	// 1. Preview phải trả cấu trúc trang hợp lệ
	pv := tpl.Preview()
	if len(pv.Blocks) == 0 {
		t.Fatalf("preview không có khối nào")
	}
	if pv.NumPH < len(vars) {
		t.Fatalf("NumPH (%d) nhỏ hơn số biến (%d)", pv.NumPH, len(vars))
	}
	if pv.PageW <= 5 || pv.PageW > 30 || pv.PageH <= 10 {
		t.Fatalf("khổ giấy bất thường: %v x %v", pv.PageW, pv.PageH)
	}

	// 2. Xóa biến đầu tiên + thay giá trị cho 2 biến kế tiếp
	delVar := vars[0].Name
	val1, val2 := "GIÁ-TRỊ-MỘT", "GIÁ-TRỊ-HAI"
	keys := make([]string, 0, 2)
	for _, v := range vars[1:] {
		if v.Name != delVar {
			keys = append(keys, v.Name)
		}
		if len(keys) == 2 {
			break
		}
	}
	out := filepath.Join(t.TempDir(), "ket-qua.docx")
	total, err := ProcessTemplateEx(src, out,
		map[string]string{keys[0]: val1, keys[1]: val2},
		map[string]bool{delVar: true})
	if err != nil {
		t.Fatalf("ProcessTemplateEx lỗi: %v", err)
	}
	if total < 2 {
		t.Fatalf("mong đợi thay ít nhất 2 thẻ, được %d", total)
	}

	// 3. Mở file kết quả kiểm tra nội dung
	tpl2, err := Load(out)
	if err != nil {
		t.Fatalf("Load kết quả lỗi: %v", err)
	}
	docXML := string(tpl2.entries["word/document.xml"])
	if !strings.Contains(docXML, val1) || !strings.Contains(docXML, val2) {
		t.Fatalf("mất giá trị đã thay: %s", docXML[:min(400, len(docXML))])
	}
	// biến đã xóa phải biến mất khỏi TOÀN BỘ các file nội dung (kể cả header/footer)
	for _, name := range tpl2.ContentFiles() {
		xml := string(tpl2.entries[name])
		if strings.Contains(xml, "{{"+delVar+"}") || strings.Contains(xml, delVar+"}}") {
			t.Fatalf("biến đã xóa %s còn sót trong %s", delVar, name)
		}
	}

	// 4. Preview lại file kết quả: không còn thẻ của biến đã xóa
	pv2 := tpl2.Preview()
	for _, blk := range pv2.Blocks {
		if blk.Type == "p" && blk.Para != nil && strings.Contains(blk.Para.Text, delVar) {
			t.Fatalf("preview kết quả còn biến đã xóa: %q", blk.Para.Text)
		}
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
