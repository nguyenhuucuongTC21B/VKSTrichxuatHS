package vi

import (
	"testing"

	"golang.org/x/text/unicode/norm"
)

// normNFD biến chuỗi sang dạng decomposed (OCR đôi khi trả về dạng này).
func normNFD(s string) string { return norm.NFD.String(s) }

// Test sách lược: văn bản tiếng Việt thật phải đạt tỉ lệ cao; chuỗi vô nghĩa
// (như OCR hỏng) phải bị chấm thấp. Ngưỡng nghiệm thu 0.85 khớp viocr.
func TestValidRatioVietnamese(t *testing.T) {
	cases := []struct {
		name string
		text string
		min  float64 // tỉ lệ tối thiểu mong đợi
		max  float64
	}{
		{"văn bản hành chính", "Kính gửi: Ủy ban nhân dân quận Hoàn Kiếm. Về việc: đề xuất sửa chữa trụ sở làm việc.", 0.95, 1.0},
		{"văn bản có số liệu", "Tổng mức đầu tư 12.500.000.000 đồng, tiến độ hoàn thành năm 2026 theo kế hoạch đã duyệt.", 0.9, 1.0},
		{"OCR hỏng nhiều", "asdk jhqw zxcv qweas zxcasd hjest khongbiet givanh aaabbb", 0, 0.3},
		{"chuỗi rỗng", "", 1, 1},
		{"chỉ số và dấu câu", "12.500.000 - 2026!?", 1, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := ValidRatio(c.text)
			if r < c.min || r > c.max {
				t.Fatalf("ValidRatio(%q) = %.3f, mong đợi trong [%.2f, %.2f]", c.text, r, c.min, c.max)
			}
		})
	}
}

// Đạt ngưỡng hay không phải khớp chuẩn viocr (0.85) cho 2 đầu phổ.
func TestThresholdGate(t *testing.T) {
	good := ValidRatio("Báo cáo tiến độ thực hiện dự án mua sắm thiết bị y tế quý III")
	bad := ValidRatio("xxqq yyzz wwvv kkpp ttrr ppqq llmm nnhh uutt")
	if good < Threshold {
		t.Fatalf("văn bản chuẩn phải đạt ≥ %.2f, được %.3f", Threshold, good)
	}
	if bad >= Threshold {
		t.Fatalf("chuỗi vô nghĩa phải dưới %.2f, được %.3f", Threshold, bad)
	}
}

// NFD (tách tổ hợp) vẫn phải tính là hợp lệ — OCR đôi khi trả về dạng decomposed.
func TestValidRatioNFD(t *testing.T) {
	nfc := "Cộng hòa xã hội chủ nghĩa Việt Nam"
	nfd := normNFD(nfc)
	if !IsValidSyllable("Cộng") || !IsValidSyllable(normNFD("Cộng")) {
		t.Fatalf("âm tiết dạng NFD bị tính là không hợp lệ")
	}
	r1, r2 := ValidRatio(nfc), ValidRatio(nfd)
	if r1 != r2 || r1 < 0.9 {
		t.Fatalf("NFC %.3f vs NFD %.3f — phải bằng nhau và ≥ 0.9", r1, r2)
	}
}

// Từ điển phải đủ lớn (18.778 âm tiết theo viocr v3).
func TestDictionarySize(t *testing.T) {
	d := load()
	if len(d.syll) < 18000 {
		t.Fatalf("từ điển quá nhỏ: %d âm tiết", len(d.syll))
	}
}
