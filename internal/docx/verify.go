package docx

// verify.go — hậu kiểm sản phẩm xuất ra, học từ văn hoá "đo bằng số, không
// cảm tính" của bench (viocr M6) và nguyên tắc "không bỏ sót im lặng" của bộ
// hiệu chỉnh có kiểm soát (viocr M4): sau khi Render/RenderEx đã thay biến,
// mở lại file .docx kết quả, ghép text từng đoạn theo đúng cách engine đọc
// (paraRe → runRe) rồi quét thẻ giữ chỗ {{ten_bien}} còn sót lại.
//
// Vì sao quét theo ĐOẠN: engine thay biến theo từng <w:p>, biến tách runs
// ("{{ten_" + "bien}}") nằm trong cùng đoạn sẽ được ghép lại khi thay — nên
// hậu kiểm cũng phải ghép theo đoạn, nếu quét cả file một lượt sẽ sinh báo
// cáo giả khi "{{" cuối đoạn này nối với "}}" đầu đoạn kia.

import (
	"fmt"
	"sort"
	"strings"

	"vkstrichxuaths/internal/normalize"
)

// VerifyDocxOutput quét file .docx ĐÃ XUẤT (hoặc bất kỳ .docx nào) và trả về
// danh sách tên biến {{...}} còn sót trong document/header/footer/footnote
// (đã chuẩn hoá theo normalize.Key, sắp xếp A→Z, không trùng).
// Danh sách rỗng = văn bản sạch, không còn thẻ giữ chỗ nào.
func VerifyDocxOutput(path string) ([]string, error) {
	t, err := Load(path)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []string
	for _, name := range t.ContentFiles() {
		xml, ok := t.entries[name]
		if !ok {
			continue
		}
		s := string(xml)
		// Mỗi đoạn: ghép text các run rồi quét placeholder — cùng quy ước với
		// replaceParagraph trong template.go nên kết quả khớp với engine thay thế.
		for _, para := range paraRe.FindAllString(s, -1) {
			var b strings.Builder
			for _, seg := range runTexts(para) {
				b.WriteString(seg)
			}
			for _, m := range phRe.FindAllStringSubmatch(b.String(), -1) {
				key := normalize.Key(m[1])
				if key == "" || seen[key] {
					continue
				}
				seen[key] = true
				out = append(out, key)
			}
		}
	}
	sort.Strings(out)
	return out, nil
}

// VerifySanity kiểm tra nhanh cấu trúc file kiểm tra: file phải đọc được và
// phải có word/document.xml — dùng để báo lỗi thân thiện từ tầng bindings.
func VerifySanity(path string) error {
	t, err := Load(path)
	if err != nil {
		return err
	}
	if _, ok := t.entries["word/document.xml"]; !ok {
		return fmt.Errorf("file %s thiếu word/document.xml — không phải .docx hợp lệ", path)
	}
	return nil
}
