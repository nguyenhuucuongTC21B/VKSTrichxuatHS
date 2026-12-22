// preview.go phân tích thân văn bản của mẫu .docx thành cấu trúc khối
// (đoạn văn / bảng) kèm định dạng cơ bản (canh lề, đậm, nghiêng, cỡ chữ, font,
// thụt đầu dòng) để giao diện vẽ khung "Xem trước Word" trước khi xuất file.
//
// Đây là bản xem trước gần đúng: lấy định dạng trực tiếp của run dài nhất trong
// mỗi đoạn; nếu run không khai báo thì về mặc định trình bày văn bản hành chính
// Việt Nam (Times New Roman 13pt). Bảng biểu vẽ dạng bảng HTML đơn giản.
package docx

import (
	"regexp"
	"strconv"
	"strings"
)

// PreviewDoc là toàn bộ cấu trúc trang gửi sang giao diện.
type PreviewDoc struct {
	Blocks  []PreviewBlock `json:"blocks"`
	PageW   float64        `json:"pageW"`   // rộng trang (cm)
	PageH   float64        `json:"pageH"`   // cao trang (cm)
	MarginT float64        `json:"marginT"` // lề trên (cm)
	MarginR float64        `json:"marginR"` // lề phải (cm)
	MarginB float64        `json:"marginB"` // lề dưới (cm)
	MarginL float64        `json:"marginL"` // lề trái (cm)
	NumPH   int            `json:"numPH"`   // tổng số thẻ {{...}} trong thân văn bản
}

// PreviewBlock là 1 khối nội dung: đoạn văn hoặc bảng.
type PreviewBlock struct {
	Type string          `json:"type"` // "p" | "table"
	Para *PreviewPara    `json:"para,omitempty"`
	Rows [][]PreviewCell `json:"rows,omitempty"` // bảng: hàng -> ô
}

// PreviewCell là 1 ô bảng.
type PreviewCell struct {
	Paras  []PreviewPara `json:"paras"`
	Span   int           `json:"span"`   // gộp ngang (w:gridSpan)
	VMerge string        `json:"vMerge"` // "" | "restart" | "continue" (gộp dọc)
}

// PreviewPara là 1 đoạn văn với định dạng cơ bản.
type PreviewPara struct {
	Text   string  `json:"text"`
	Align  string  `json:"align"`  // left | center | right | justify
	Bold   bool    `json:"bold"`
	Italic bool    `json:"italic"`
	Size   float64 `json:"size"`  // cỡ chữ (pt), 0 = mặc định
	Font   string  `json:"font"`  // tên font, "" = mặc định
	Indent float64 `json:"indent"` // thụt đầu dòng (cm), 0 = không
}

var (
	// Khối thân văn bản: đoạn <w:p> hoặc bảng <w:tbl> theo đúng thứ tự.
	blockRe = regexp.MustCompile(`(?s)<w:p(?:\s[^>]*)?>.*?</w:p>|<w:tbl(?:\s[^>]*)?>.*?</w:tbl>`)
	// Hàng / ô trong bảng.
	trRe = regexp.MustCompile(`(?s)<w:tr(?:\s[^>]*)?>.*?</w:tr>`)
	tcRe = regexp.MustCompile(`(?s)<w:tc(?:\s[^>]*)?>.*?</w:tc>`)
	// Run <w:r>...</w:r> để tìm định dạng của run dài nhất.
	runBlockRe = regexp.MustCompile(`(?s)<w:r(?:\s[^>]*)?>.*?</w:r>`)
	// Chuỗi token trong đoạn: text (w:t), xuống dòng (w:br), tab (w:tab).
	paraTokRe = regexp.MustCompile(`(?s)<w:t(?:\s[^>]*)?>(.*?)</w:t>|<w:br(?:\s[^>]*)?(?:\s+w:type="page")?\s*/>|<w:tab(?:\s[^>]*)?/>`)
	// Thuộc tính định dạng.
	jcRe       = regexp.MustCompile(`<w:jc w:val="([a-z]+)"\s*/>`)
	boldRe     = regexp.MustCompile(`<w:b(?:\s[^>]*)?/>`)
	italicRe   = regexp.MustCompile(`<w:i(?:\s[^>]*)?/>`)
	szRe       = regexp.MustCompile(`<w:sz w:val="(\d+)"\s*/>`)
	fontRe     = regexp.MustCompile(`<w:rFonts[^>]*w:ascii="([^"]+)"`)
	indRe      = regexp.MustCompile(`<w:ind[^>]*w:firstLine="(\d+)"`)
	gridSpanRe = regexp.MustCompile(`<w:gridSpan w:val="(\d+)"\s*/>`)
	vMergeRe   = regexp.MustCompile(`<w:vMerge(?:\s+w:val="(\w+)")?\s*/>`)
	pgSzRe     = regexp.MustCompile(`<w:pgSz[^>]*w:w="(\d+)"[^>]*w:h="(\d+)"`)
	pgMarRe    = regexp.MustCompile(`<w:pgMar[^>]*w:top="(\d+)"[^>]*w:right="(\d+)"[^>]*w:bottom="(\d+)"[^>]*w:left="(\d+)"`)
	bodyRe     = regexp.MustCompile(`(?s)<w:body(?:\s[^>]*)?>(.*)</w:body>`)
	rPrRe      = regexp.MustCompile(`(?s)<w:rPr(?:\s[^>]*)?>.*?</w:rPr>`)
)

const twipsPerCm = 567.0

// Preview phân tích document.xml thành cấu trúc trang xem trước.
func (t *Template) Preview() *PreviewDoc {
	xml := string(t.entries["word/document.xml"])
	p := &PreviewDoc{
		PageW: 21.0, PageH: 29.7, // A4 mặc định
		MarginT: 2.0, MarginR: 1.5, MarginB: 2.0, MarginL: 2.5, // lề Nghị định 30/2020
	}

	body := xml
	if m := bodyRe.FindStringSubmatch(xml); m != nil {
		body = m[1]
	}
	if m := pgSzRe.FindStringSubmatch(xml); m != nil {
		p.PageW = twToCm(m[1])
		p.PageH = twToCm(m[2])
	}
	if m := pgMarRe.FindStringSubmatch(xml); m != nil {
		p.MarginT = twToCm(m[1])
		p.MarginR = twToCm(m[2])
		p.MarginB = twToCm(m[3])
		p.MarginL = twToCm(m[4])
	}

	for _, blk := range blockRe.FindAllString(body, -1) {
		if strings.HasPrefix(blk, "<w:tbl") {
			p.Blocks = append(p.Blocks, PreviewBlock{Type: "table", Rows: parseTable(blk)})
		} else {
			p.Blocks = append(p.Blocks, PreviewBlock{Type: "p", Para: parsePreviewPara(blk)})
		}
	}

	// đếm số thẻ giữ chỗ trong toàn bộ văn bản
	for _, blk := range p.Blocks {
		if blk.Type == "p" && blk.Para != nil {
			p.NumPH += len(phRe.FindAllStringIndex(blk.Para.Text, -1))
			continue
		}
		for _, row := range blk.Rows {
			for _, cell := range row {
				for _, cp := range cell.Paras {
					p.NumPH += len(phRe.FindAllStringIndex(cp.Text, -1))
				}
			}
		}
	}
	return p
}

func twToCm(s string) float64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v <= 0 {
		return 0
	}
	return round1(v / twipsPerCm)
}

func round1(v float64) float64 { return float64(int(v*10+0.5)) / 10 }

// parseTable phân tích bảng thành các hàng/ô (không hỗ trợ bảng lồng — hiếm gặp).
func parseTable(tbl string) [][]PreviewCell {
	var rows [][]PreviewCell
	for _, tr := range trRe.FindAllString(tbl, -1) {
		var row []PreviewCell
		for _, tc := range tcRe.FindAllString(tr, -1) {
			cell := PreviewCell{Span: 1}
			if m := gridSpanRe.FindStringSubmatch(tc); m != nil {
				if v, err := strconv.Atoi(m[1]); err == nil && v > 0 {
					cell.Span = v
				}
			}
			if m := vMergeRe.FindStringSubmatch(tc); m != nil {
				if m[1] == "" {
					cell.VMerge = "continue"
				} else {
					cell.VMerge = m[1]
				}
			}
			for _, para := range paraRe.FindAllString(tc, -1) {
				cell.Paras = append(cell.Paras, *parsePreviewPara(para))
			}
			if len(cell.Paras) == 0 {
				cell.Paras = []PreviewPara{{}}
			}
			row = append(row, cell)
		}
		if len(row) > 0 {
			rows = append(rows, row)
		}
	}
	return rows
}

// parsePreviewPara trích text (kèm xuống dòng/tab) và định dạng của run dài nhất.
func parsePreviewPara(para string) *PreviewPara {
	p := &PreviewPara{Align: "left"}
	var b strings.Builder
	for _, m := range paraTokRe.FindAllStringSubmatch(para, -1) {
		switch {
		case strings.HasPrefix(m[0], "<w:br"):
			b.WriteString("\n")
		case strings.HasPrefix(m[0], "<w:tab"):
			b.WriteString("\t")
		default:
			b.WriteString(unescapeXML(m[1]))
		}
	}
	p.Text = b.String()

	if m := jcRe.FindStringSubmatch(para); m != nil {
		switch m[1] {
		case "center", "right", "left":
			p.Align = m[1]
		case "both", "distribute":
			p.Align = "justify"
		}
	}
	if m := indRe.FindStringSubmatch(para); m != nil {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil && v > 0 {
			p.Indent = round1(v / twipsPerCm)
		}
	}

	// định dạng của run dài nhất (đại diện cho đoạn)
	if best := bestRunXML(para); best != "" {
		applyRunFormat(best, p)
	}
	return p
}

// bestRunXML tìm XML của run có text dài nhất trong đoạn.
func bestRunXML(para string) string {
	best, bestLen := "", -1
	for _, run := range runBlockRe.FindAllString(para, -1) {
		var rl strings.Builder
		for _, m := range paraTokRe.FindAllStringSubmatch(run, -1) {
			if strings.HasPrefix(m[0], "<w:t") {
				rl.WriteString(unescapeXML(m[1]))
			}
		}
		if n := len([]rune(rl.String())); n > bestLen {
			bestLen = n
			best = run
		}
	}
	return best
}

// applyRunFormat đọc rPr của run XML và gán vào PreviewPara.
func applyRunFormat(runXML string, p *PreviewPara) {
	rpr := ""
	if m := rPrRe.FindStringSubmatch(runXML); m != nil {
		rpr = m[0]
	}
	if rpr != "" {
		if boldRe.MatchString(rpr) && !strings.Contains(rpr, `<w:b w:val="0"/>`) && !strings.Contains(rpr, `<w:b w:val="false"/>`) {
			p.Bold = true
		}
		if italicRe.MatchString(rpr) && !strings.Contains(rpr, `<w:i w:val="0"/>`) && !strings.Contains(rpr, `<w:i w:val="false"/>`) {
			p.Italic = true
		}
		if m := szRe.FindStringSubmatch(rpr); m != nil {
			if v, err := strconv.ParseFloat(m[1], 64); err == nil && v > 0 {
				p.Size = v / 2
			}
		}
		if m := fontRe.FindStringSubmatch(rpr); m != nil {
			p.Font = m[1]
		}
	}
}
