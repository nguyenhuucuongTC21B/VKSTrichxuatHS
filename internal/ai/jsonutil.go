package ai

import "strings"

// ExtractJSON tìm và trả về chuỗi JSON đầu tiên (đối tượng {...} hoặc mảng [...])
// nằm trong văn bản do model sinh ra. Model nhỏ thường kèm lời dẫn trước JSON,
// hàm này quét theo cặp ngoặc cân bằng và bỏ qua nội dung bên trong chuỗi (").
func ExtractJSON(s string) (string, bool) {
	start := -1
	var open, close byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '{' || c == '[' {
			start = i
			if c == '{' {
				open, close = '{', '}'
			} else {
				open, close = '[', ']'
			}
			break
		}
	}
	if start < 0 {
		return "", false
	}
	depth := 0
	inStr := false
	esc := false
	for i := start; i < len(s); i++ {
		c := s[i]
		if inStr {
			switch {
			case esc:
				esc = false
			case c == '\\':
				esc = true
			case c == '"':
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case open:
			depth++
		case close:
			depth--
			if depth == 0 {
				return s[start : i+1], true
			}
		}
	}
	return "", false
}

// CleanOutput loại bỏ khối suy luận <think>...</think> (Qwen3) và dọn khoảng trắng.
func CleanOutput(s string) string {
	if a := strings.Index(s, "<think>"); a >= 0 {
		if b := strings.Index(s[a:], "</think>"); b >= 0 {
			s = s[:a] + s[a+b+len("</think>"):]
		} else {
			// khối think chưa đóng (bị cắt do hết token): bỏ toàn bộ phần sau đó
			s = s[:a]
		}
	}
	s = strings.ReplaceAll(s, "<think>", "")
	s = strings.ReplaceAll(s, "</think>", "")
	return strings.TrimSpace(s)
}

// StripThink trả về nội dung đã bỏ khối <think> (giữ hành vi cũ cho code gọi ngoài).
func StripThink(s string) string { return CleanOutput(s) }
