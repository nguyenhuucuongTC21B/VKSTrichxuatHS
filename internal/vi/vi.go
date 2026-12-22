// Package vi — cổng chất lượng văn bản tiếng Việt, port từ bộ hiệu chỉnh có
// kiểm soát M4 của dự án viocr (nguồn: github.com/nguyenhuucuongTC21B/viocr).
//
// Dùng để CHẤM chất lượng kết quả OCR: tỉ lệ âm tiết tiếng Việt hợp lệ
// (đối chiếu từ điển 18.778 âm tiết sinh từ hunspell vi — nhúng sẵn) phải
// đạt ≥ 85% thì văn bản mới đáng tin (đây cũng là ngưỡng phân loại
// "trang chữ / trang scan" của viocr pipeline.go — textValidRatio).
//
// Thuần Go, không CGO; từ điển nhúng vào exe bằng go:embed.
package vi

import (
	"embed"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

//go:embed assets/vi_syllables.txt
var syllFS embed.FS

// Threshold là ngưỡng nghiệm thu chất lượng văn bản (tỉ lệ âm tiết hợp lệ).
// Trùng textValidRatio của viocr pipeline — tinh chỉnh trên gold set, không
// đóng cứng vào logic: caller so sánh tự do.
const Threshold = 0.85

type dict struct {
	syll map[string]struct{}
}

var instance *dict

// load nạp từ điển âm tiết một lần duy nhất (lowercase, NFC).
func load() *dict {
	if instance != nil {
		return instance
	}
	d := &dict{syll: map[string]struct{}{}}
	b, err := syllFS.ReadFile("assets/vi_syllables.txt")
	if err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			w := strings.TrimSpace(line)
			if w == "" {
				continue
			}
			d.syll[norm.NFC.String(strings.ToLower(w))] = struct{}{}
		}
	}
	instance = d
	return d
}

// IsValidSyllable kiểm tra 1 từ có phải âm tiết tiếng Việt hợp lệ không
// (bỏ qua hoa/thường, chấp nhận cả dạng NFC lẫn NFD).
func IsValidSyllable(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return true // khoảng trắng không phải lỗi
	}
	d := load()
	_, ok := d.syll[norm.NFC.String(strings.ToLower(s))]
	return ok
}

// ValidRatio trả về tỉ lệ token thuần chữ hợp lệ trong chuỗi (0..1).
// Chuỗi không có token chữ nào → 1 (không có gì để sai).
func ValidRatio(s string) float64 {
	d := load()
	toks := tokenWords(s)
	if len(toks) == 0 {
		return 1
	}
	ok := 0
	for _, t := range toks {
		_, good := d.syll[norm.NFC.String(strings.ToLower(t))]
		if good {
			ok++
		}
	}
	return float64(ok) / float64(len(toks))
}

// tokenWords tách các token thuần chữ trong chuỗi (giữ nguyên logic viocr
// corrector.go, bổ sung: ký tự Mark (dấu tổ hợp NFD) tính vào từ — nếu chỉ
// IsLetter thì "Việt" dạng NFD bị đứt thành "Vie" + "t" và bị chấm sai).
func tokenWords(s string) []string {
	var out []string
	cur := ""
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsMark(r) {
			cur += string(r)
		} else if cur != "" {
			out = append(out, cur)
			cur = ""
		}
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}
