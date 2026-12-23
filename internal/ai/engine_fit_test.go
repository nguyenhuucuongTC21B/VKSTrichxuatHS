package ai

import (
	"strings"
	"testing"
)

// engine_fit_test.go — test các helper chống tràn ngữ cảnh của v1.1.4.
// (FitUserText/countTokens cần model đã nạp nên được test qua logic ước
// lượng + cắt; xác minh tokenizer thật chỉ chạy khi model có sẵn.)

func TestEstimateTokens(t *testing.T) {
	if got := estimateTokens(""); got != 0 {
		t.Fatalf("chuỗi rỗng phải ra 0, được %d", got)
	}
	if got := estimateTokens("x"); got != 1 {
		t.Fatalf("1 ký tự phải tròn lên 1 token, được %d", got)
	}
	// 250 ký tự → 100 token (2.5 ký tự/token)
	if got := estimateTokens(strings.Repeat("ạ", 250)); got != 100 {
		t.Fatalf("250 ký tự → 100 token, được %d", got)
	}
}

func TestTrimMiddleRunes(t *testing.T) {
	// Chuỗi ngắn — không cắt.
	s := "Dòng thứ nhất\nDòng thứ hai"
	if got := trimMiddleRunes(s, 1000); got != s {
		t.Fatalf("chuỗi ngắn không được cắt: %q", got)
	}
	// Chuỗi dài — còn đúng maxChars + giữ cả đầu lẫn cuối.
	long := strings.Repeat("Kính gửi Ủy ban nhân dân.\n", 200) // 5200 ký tự
	got := trimMiddleRunes(long, 600)
	if n := len([]rune(got)); n > 600+utf8NoteOverhead() {
		t.Fatalf("vượt maxChars: %d > %d", n, 600)
	}
	if !strings.HasPrefix(got, "Kính gửi Ủy ban nhân dân.") {
		t.Fatalf("mất phần đầu (thể thức): %q", got[:40])
	}
	if !strings.HasSuffix(strings.TrimSpace(got), "Kính gửi Ủy ban nhân dân.") {
		t.Fatalf("mất phần cuối: %q", got[len(got)-60:])
	}
	if !strings.Contains(got, "[đã lược bớt phần giữa") {
		t.Fatalf("thiếu ghi chú cắt: %q", got[280:340])
	}
}

func utf8NoteOverhead() int {
	return 20 // biên cho ghi chú + ranh giới dòng
}

// Cắt tại ranh giới dòng: không gãy giữa câu ở phần đầu.
func TestTrimMiddleCutsAtLineBoundary(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 100; i++ {
		b.WriteString(strings.Repeat("ạ", 50) + "\n")
	}
	got := trimMiddleRunes(b.String(), 500)
	head := got[:strings.Index(got, "\n...[")]
	if !strings.HasSuffix(head, strings.Repeat("ạ", 50)) || strings.HasSuffix(head, "\n") {
		t.Fatalf("phần đầu phải kết thúc trọn một dòng: %q", head[len(head)-20:])
	}
}
