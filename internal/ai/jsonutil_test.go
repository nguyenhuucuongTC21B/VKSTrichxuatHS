package ai

import (
	"strings"
	"testing"
)

func TestExtractJSONObjectWithPrefix(t *testing.T) {
	s := `Kết quả trích xuất là: {"ten": "Nguyen Van A", "số": 123} cảm ơn.`
	got, ok := ExtractJSON(s)
	if !ok {
		t.Fatal("không tìm thấy JSON")
	}
	if got != `{"ten": "Nguyen Van A", "số": 123}` {
		t.Fatalf("sai: %s", got)
	}
}

func TestExtractJSONArray(t *testing.T) {
	s := `Danh sách: [{"a":1},{"b":2}]`
	got, ok := ExtractJSON(s)
	if !ok || got != `[{"a":1},{"b":2}]` {
		t.Fatalf("got=%q ok=%v", got, ok)
	}
}

func TestExtractJSONBracesInString(t *testing.T) {
	s := `{"note": "dấu ngoặc } bên trong chuỗi", "x": {"y": 1}}`
	got, ok := ExtractJSON(s)
	if !ok {
		t.Fatal("không tìm thấy JSON")
	}
	if !strings.HasSuffix(got, "}}") {
		t.Fatalf("cắt sai: %s", got)
	}
}

func TestExtractJSONEscape(t *testing.T) {
	s := `{"a": "ký tự } và \"quoted\" }", "b": 2}`
	got, ok := ExtractJSON(s)
	if !ok || got != s {
		t.Fatalf("got=%q", got)
	}
}

func TestExtractJSONNone(t *testing.T) {
	if _, ok := ExtractJSON("không có gì cả"); ok {
		t.Fatal("không nên tìm thấy")
	}
	if _, ok := ExtractJSON("{ chưa đóng"); ok {
		t.Fatal("JSON chưa đóng không nên trả về")
	}
}

func TestCleanOutput(t *testing.T) {
	in := "<think>ta cần suy nghĩ kỹ...</think>\nNội dung chính đây."
	out := CleanOutput(in)
	if out != "Nội dung chính đây." {
		t.Fatalf("got=%q", out)
	}
	// think chưa đóng (bị cắt giữa chừng) -> bỏ từ <think>
	out2 := CleanOutput("<think>phần suy luận bị cắt")
	if strings.Contains(out2, "suy luận") {
		t.Fatalf("got=%q", out2)
	}
	// không có think
	out3 := CleanOutput("  Xin trình Ban Giám đốc.  ")
	if out3 != "Xin trình Ban Giám đốc." {
		t.Fatalf("got=%q", out3)
	}
}
