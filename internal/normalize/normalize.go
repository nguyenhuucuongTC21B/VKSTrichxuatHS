// Package normalize chứa các hàm chuẩn hoá chuỗi dùng chung cho các module.
package normalize

import (
	"strings"

	"golang.org/x/text/unicode/norm"
)

// Key chuẩn hoá tên biến/key JSON: bỏ dấu tiếng Việt (đ -> d), chữ thường,
// trim, khoảng trắng và dấu gạch ngang đổi thành gạch dưới.
// "Kinh phí" -> "kinh_phi"; "{{ Ten_Bien }}" == "{{ten_bien}}".
func Key(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ToLower(s)
	// Bỏ dấu tiếng Việt: tách NFD rồi loại các ký tự kết hợp (combining marks)
	s = norm.NFD.String(s)
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r >= 0x0300 && r <= 0x036f { // combining diacritical marks
			continue
		}
		b.WriteRune(r)
	}
	s = b.String()
	s = strings.ReplaceAll(s, "đ", "d")
	s = strings.NewReplacer(" ", "_", "-", "_", "\t", "_", "/", "_", ".", "_").Replace(s)
	// gộp gạch dưới liền kề
	for strings.Contains(s, "__") {
		s = strings.ReplaceAll(s, "__", "_")
	}
	return strings.Trim(s, "_")
}
