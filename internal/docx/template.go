// Package docx là bộ máy biến mẫu (template engine) cho file .docx:
//   - Quét toàn bộ thẻ giữ chỗ {{ten_bien}} trong document, header, footer, footnote.
//   - Thay thế thẻ bằng nội dung mới nhưng GIỮ NGUYÊN 100% định dạng gốc:
//     thẻ được thay vào đúng run (w:r) chứa nó nên kế thừa font, cỡ chữ, màu,
//     đậm/nghiêng của run đó; bảng biểu, danh sách, hình ảnh, thể thức không bị tác động.
//
// Cách làm: .docx là file zip chứa XML (OOXML). Ta chỉ sửa phần text bên trong
// các thẻ <w:t> của word/document.xml và các file header/footer, sau đó đóng gói
// lại zip với toàn bộ entry khác giữ nguyên từng byte. Thư viện chuẩn Go (stdlib).
package docx

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"

	"vkstrichxuaths/internal/normalize"
)

var (
	// Paragraph: <w:p> hoặc <w:p attr...> ... </w:p> (paragraph không lồng nhau trong OOXML).
	paraRe = regexp.MustCompile(`(?s)<w:p(?:\s[^>]*)?>.*?</w:p>`)
	// Run text: <w:t> hoặc <w:t xml:space="preserve"> ... </w:t>.
	// <w:tab/>, <w:tc>, <w:tbl>... không khớp vì sau "w:t" phải là dấu cách hoặc ">".
	runRe = regexp.MustCompile(`(?s)<w:t(?:\s[^>]*)?>(.*?)</w:t>`)
	// Thẻ giữ chỗ {{ten_bien}} (cho phép khoảng trắng thừa).
	phRe = regexp.MustCompile(`\{\{\s*([^{}]+?)\s*\}\}`)
)

// contentFileRe khớp các file XML chứa văn bản cần quét/thay thế.
var contentFileRe = regexp.MustCompile(`^word/(document|header[0-9]*|footer[0-9]*|footnotes|endnotes)\.xml$`)

// Template là file .docx đã mở (nội bộ dạng map entry -> bytes).
type Template struct {
	entries map[string][]byte
	headers map[string]zip.FileHeader
	names   []string
}

// Load mở file .docx vào bộ nhớ.
func Load(path string) (*Template, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("không mở được file .docx: %w", err)
	}
	defer func() { _ = zr.Close() }()

	t := &Template{
		entries: map[string][]byte{},
		headers: map[string]zip.FileHeader{},
		names:   make([]string, 0, len(zr.File)),
	}
	for _, f := range zr.File {
		data, err := readAll(f)
		if err != nil {
			return nil, fmt.Errorf("đọc entry %s lỗi: %w", f.Name, err)
		}
		t.entries[f.Name] = data
		t.headers[f.Name] = f.FileHeader
		t.names = append(t.names, f.Name)
	}
	if _, ok := t.entries["word/document.xml"]; !ok {
		return nil, fmt.Errorf("file không đúng cấu trúc .docx (thiếu word/document.xml)")
	}
	return t, nil
}

func readAll(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	return io.ReadAll(rc)
}

// ContentFiles trả danh sách file XML văn bản (document + header/footer/footnotes).
func (t *Template) ContentFiles() []string {
	var out []string
	for _, n := range t.names {
		if contentFileRe.MatchString(n) {
			out = append(out, n)
		}
	}
	return out
}

// VarInfo mô tả một thẻ giữ chỗ phát hiện được trong mẫu.
type VarInfo struct {
	Name    string // tên biến đã chuẩn hoá (lowercase, snake_case)
	Count   int    // số lần xuất hiện
	Context string // đoạn văn bản bao quanh lần xuất hiện đầu (để AI hiểu ngữ cảnh)
}

// Scan quét toàn bộ thẻ {{...}} trong template.
func (t *Template) Scan() []VarInfo {
	var order []string
	agg := map[string]*VarInfo{}
	for _, name := range t.ContentFiles() {
		xml := string(t.entries[name])
		for _, para := range paraRe.FindAllString(xml, -1) {
			combined := strings.Join(runTexts(para), "")
			if !strings.Contains(combined, "{{") {
				continue
			}
			for _, m := range phRe.FindAllStringSubmatchIndex(combined, -1) {
				key := normalize.Key(combined[m[2]:m[3]])
				if key == "" {
					continue
				}
				if v, ok := agg[key]; ok {
					v.Count++
					continue
				}
				a := m[0]
				b := m[1]
				if a > 80 {
					a -= 80
				} else {
					a = 0
				}
				ctx := combined[a:]
				if b+80 < len(ctx) {
					ctx = ctx[:b+80-a]
				}
				ctx = strings.TrimSpace(ctx)
				agg[key] = &VarInfo{Name: key, Count: 1, Context: ctx}
				order = append(order, key)
			}
		}
	}
	out := make([]VarInfo, 0, len(order))
	for _, k := range order {
		out = append(out, *agg[k])
	}
	return out
}

// runTexts trích phần text của tất cả thẻ <w:t> trong đoạn XML (đã unescape).
func runTexts(xml string) []string {
	var out []string
	for _, m := range runRe.FindAllStringSubmatch(xml, -1) {
		out = append(out, unescapeXML(m[1]))
	}
	return out
}

// Replace thay thế các thẻ {{bien}} theo values (key đã chuẩn hoá) trong 1 file XML.
// Trả về XML mới và số thẻ đã thay.
func Replace(xml string, values map[string]string) (string, int) {
	count := 0
	newXML := paraRe.ReplaceAllStringFunc(xml, func(para string) string {
		return replaceParagraph(para, values, &count)
	})
	return newXML, count
}

func replaceParagraph(para string, values map[string]string, count *int) string {
	locs := runRe.FindAllStringSubmatchIndex(para, -1)
	if locs == nil {
		return para
	}

	type runSpan struct {
		mStart, mEnd int // vị trí toàn thẻ <w:t>..</w:t> trong para
		tStart, tEnd int // vị trí phần text bên trong
		text         string
	}
	runs := make([]runSpan, 0, len(locs))
	for _, m := range locs {
		runs = append(runs, runSpan{
			mStart: m[0], mEnd: m[1],
			tStart: m[2], tEnd: m[3],
			text: unescapeXML(para[m[2]:m[3]]),
		})
	}

	// Vị trí mỗi run trong chuỗi text gộp (để ánh xạ placeholder -> runs).
	starts := make([]int, len(runs))
	offs := 0
	for i, r := range runs {
		starts[i] = offs
		offs += len([]rune(r.text))
	}
	combined := strings.Join(runTexts(para), "")

	all := phRe.FindAllStringSubmatchIndex(combined, -1)
	if all == nil {
		return para
	}

	type edit struct {
		runIdx int
		s, e   int // khoảng thay thế trong text của run (theo rune)
		repl   string
	}
	var edits []edit
	changed := false

	for _, m := range all {
		key := normalize.Key(combined[m[2]:m[3]])
		val, ok := values[key]
		if !ok {
			continue // không có giá trị -> giữ nguyên thẻ (không gây vòng lặp vì chỉ xử lý 1 lượt)
		}
		changed = true
		*count++

		a := runeIndexToRunePos(combined, m[0])
		b := runeIndexToRunePos(combined, m[1])

		firstRun := -1
		for i, r := range runs {
			rs := starts[i]
			re := rs + len([]rune(r.text))
			if re <= a || rs >= b {
				continue
			}
			if firstRun < 0 {
				firstRun = i
			}
			s := a - rs
			if s < 0 {
				s = 0
			}
			e := b - rs
			if e > len([]rune(r.text)) {
				e = len([]rune(r.text))
			}
			repl := ""
			if i == firstRun {
				repl = val // toàn bộ nội dung thay thế nằm trong run đầu (giữ định dạng run đó)
			}
			edits = append(edits, edit{runIdx: i, s: s, e: e, repl: repl})
		}
	}
	if !changed {
		return para
	}

	// Gom sửa đổi theo run, áp dụng từ phải sang trái để vị trí không trôi.
	byRun := map[int][]edit{}
	for _, ed := range edits {
		byRun[ed.runIdx] = append(byRun[ed.runIdx], ed)
	}
	for i, r := range runs {
		list := byRun[i]
		if len(list) == 0 {
			continue
		}
		chars := []rune(r.text)
		// sắp xếp giảm dần theo s
		for x := 0; x < len(list); x++ {
			for y := x + 1; y < len(list); y++ {
				if list[y].s > list[x].s {
					list[x], list[y] = list[y], list[x]
				}
			}
		}
		for _, ed := range list {
			if ed.e > len(chars) {
				ed.e = len(chars)
			}
			chars = append(chars[:ed.s], append([]rune(ed.repl), chars[ed.e:]...)...)
		}
		runs[i].text = string(chars)
	}

	// Tái dựng XML: thay từng thẻ <w:t> bằng thẻ mới (desc theo mStart).
	out := para
	for i := len(runs) - 1; i >= 0; i-- {
		r := runs[i]
		_, edited := byRun[i]
		if !edited {
			continue
		}
		openTag := para[r.mStart:r.tStart]
		if !strings.Contains(openTag, "xml:space") && r.text != strings.TrimSpace(r.text) {
			openTag = strings.TrimSuffix(openTag, ">") + ` xml:space="preserve">`
		}
		newTag := openTag + xmlTextContent(r.text) + "</w:t>"
		out = out[:r.mStart] + newTag + out[r.mEnd:]
	}
	return out
}

// blockTokRe khớp token mở/đóng các khối cấu trúc để xác định đoạn nào nằm
// bên trong ô bảng hoặc khung văn bản (text box) — những đoạn đó không được
// gỡ bỏ vì sẽ phá cấu trúc XML (ô bảng phải có ít nhất 1 đoạn).
var blockTokRe = regexp.MustCompile(`</?w:(tbl|tr|tc|p|txbxContent)[\s/>]`)

// protectedDepths quét XML và trả về "độ sâu được bảo vệ" (số w:tc + w:txbxContent
// đang mở) tại vị trí bắt đầu của mỗi đoạn <w:p>. Độ sâu > 0 nghĩa là đoạn nằm
// trong ô bảng hoặc text box — phải giữ nguyên dù trống.
func protectedDepths(xml string) map[int]int {
	out := map[int]int{}
	depth := 0
	for _, m := range blockTokRe.FindAllStringSubmatchIndex(xml, -1) {
		name := xml[m[2]:m[3]]
		closing := xml[m[0]+1] == '/'
		selfClose := xml[m[1]-1] == '/'
		switch name {
		case "tc", "txbxContent":
			switch {
			case closing:
				depth--
			case !selfClose:
				depth++
			}
		case "p":
			if !closing && !selfClose {
				out[m[0]] = depth
			}
		}
	}
	return out
}

// protectedContent báo đoạn XML có chứa ảnh/trường tự động/liên kết không —
// những đoạn này không được gỡ dù phần text trống.
func protectedContent(para string) bool {
	for _, mark := range []string{"<w:drawing", "<w:pict", "<w:object", "<w:fldChar", "<w:instrText", "<w:hyperlink"} {
		if strings.Contains(para, mark) {
			return true
		}
	}
	return false
}

// ReplaceEx thay thẻ giữ chỗ theo values như Replace, đồng thời xử lý biến bị xóa:
//   - biến có tên trong deleted (key đã chuẩn hoá) được thay bằng chuỗi rỗng;
//   - đoạn văn chứa biến đã xóa mà trở nên hoàn toàn trống sau khi thay, không nằm
//     trong ô bảng/text box và không chứa ảnh/trường tự động thì được gỡ bỏ hẳn
//     khỏi XML để văn bản xuất ra không còn dòng trắng.
func ReplaceEx(xml string, values map[string]string, deleted map[string]bool) (string, int) {
	if len(deleted) == 0 {
		return Replace(xml, values)
	}
	eff := make(map[string]string, len(values)+len(deleted))
	for k, v := range values {
		eff[normalize.Key(k)] = v
	}
	for k := range deleted {
		if k = normalize.Key(k); k != "" {
			eff[k] = ""
		}
	}

	depths := protectedDepths(xml)
	count := 0
	var b strings.Builder
	pos := 0
	for _, loc := range paraRe.FindAllStringSubmatchIndex(xml, -1) {
		start, end := loc[0], loc[1]
		if start > pos {
			b.WriteString(xml[pos:start])
		}
		para := xml[start:end]
		if dropPara(para, depths[start], eff, deleted) {
			// gỡ bỏ đoạn: không ghi gì ra kết quả
		} else {
			b.WriteString(replaceParagraph(para, eff, &count))
		}
		pos = end
	}
	b.WriteString(xml[pos:])
	return b.String(), count
}

// dropPara quyết định có gỡ bỏ đoạn văn này không: phải chứa ít nhất 1 biến đã
// xóa, thành trống hoàn toàn sau khi thay thế, nằm ngoài bảng/text box và
// không chứa ảnh/trường tự động.
func dropPara(para string, depth int, eff map[string]string, deleted map[string]bool) bool {
	if depth > 0 {
		return false
	}
	if protectedContent(para) {
		return false
	}
	combined := strings.Join(runTexts(para), "")
	hasDeleted := false
	for _, m := range phRe.FindAllStringSubmatch(combined, -1) {
		if deleted[normalize.Key(m[1])] {
			hasDeleted = true
			break
		}
	}
	if !hasDeleted {
		return false
	}
	replaced, _ := Replace(para, eff)
	after := strings.Join(runTexts(replaced), "")
	return strings.TrimSpace(after) == ""
}

// runeIndexToRunePos đổi vị trí byte sang vị trí rune (placeholder key là rune-safe).
func runeIndexToRunePos(s string, bytePos int) int {
	if bytePos >= len(s) {
		return len([]rune(s))
	}
	return len([]rune(s[:bytePos]))
}

// xmlTextContent biến text thành nội dung an toàn cho thẻ <w:t>:
// escape ký tự XML và chuyển \n thành <w:br/> để xuống dòng trong Word.
func xmlTextContent(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = escapeXML(l)
	}
	return strings.Join(lines, "<w:br/>")
}

var xmlUnescaper = strings.NewReplacer(
	"&amp;", "&", "&lt;", "<", "&gt;", ">", "&quot;", "\"", "&apos;", "'",
)

var xmlEscaper = strings.NewReplacer(
	"&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;",
)

func unescapeXML(s string) string {
	if !strings.Contains(s, "&") {
		return s
	}
	// xử lý entity dạng số trước (&#123; / &#x1A;)
	if strings.Contains(s, "&#") {
		numRe := regexp.MustCompile(`&#(x?[0-9A-Fa-f]+);`)
		s = numRe.ReplaceAllStringFunc(s, func(m string) string {
			hexMode := strings.HasPrefix(m[2:], "x") || strings.HasPrefix(m[2:], "X")
			digits := m[2 : len(m)-1]
			var n int64
			var err error
			if hexMode {
				n, err = strconv.ParseInt(digits[1:], 16, 32)
			} else {
				n, err = strconv.ParseInt(digits, 10, 32)
			}
			if err != nil || n <= 0 {
				return m
			}
			return string(rune(n))
		})
	}
	return xmlUnescaper.Replace(s)
}

func escapeXML(s string) string { return xmlEscaper.Replace(s) }

// SaveAs đóng gói template thành file .docx mới. replacements là các entry
// đã sửa (tên entry -> bytes mới); các entry khác được chép nguyên vẹn,
// nhờ đó mọi style, numbering, hình ảnh, header/footer của mẫu đều giữ nguyên.
func (t *Template) SaveAs(outPath string, replacements map[string][]byte) error {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range t.names {
		hdr := t.headers[name]
		// ép nén deflate để file gọn (Word mặc định deflate)
		hdr.Method = zip.Deflate
		w, err := zw.CreateHeader(&hdr)
		if err != nil {
			return err
		}
		data := t.entries[name]
		if repl, ok := replacements[name]; ok {
			data = repl
		}
		if _, err := w.Write(data); err != nil {
			return err
		}
	}
	if err := zw.Close(); err != nil {
		return err
	}
	return os.WriteFile(outPath, buf.Bytes(), 0o644)
}

// ProcessTemplate là API cao cấp: mở mẫu, thay thẻ theo values, lưu file mới.
// values: key đã chuẩn hoá (lowercase snake_case) -> nội dung thay thế.
// Trả về tổng số thẻ đã thay thế.
func ProcessTemplate(srcPath, outPath string, values map[string]string) (int, error) {
	return ProcessTemplateEx(srcPath, outPath, values, nil)
}

// ProcessTemplateEx như ProcessTemplate nhưng kèm danh sách biến bị xóa:
// biến trong deleted được thay bằng chuỗi rỗng và đoạn trống chứa nó bị gỡ hẳn.
func ProcessTemplateEx(srcPath, outPath string, values map[string]string, deleted map[string]bool) (int, error) {
	t, err := Load(srcPath)
	if err != nil {
		return 0, err
	}
	total := 0
	repl := map[string][]byte{}
	for _, name := range t.ContentFiles() {
		newXML, n := ReplaceEx(string(t.entries[name]), values, deleted)
		if n > 0 {
			repl[name] = []byte(newXML)
			total += n
		}
	}
	if err := t.SaveAs(outPath, repl); err != nil {
		return 0, fmt.Errorf("không ghi được file .docx: %w", err)
	}
	return total, nil
}
