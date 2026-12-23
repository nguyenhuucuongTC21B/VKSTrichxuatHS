// Package extractor thực hiện 2 nhiệm vụ của Tab 1:
//   - Auto-Detect Schema: cho AI đọc 1 file PDF mẫu và đề xuất bộ trường dữ liệu.
//   - Lọc hàng loạt: trích xuất giá trị các trường đã chốt từ từng file PDF.
package extractor

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"vkstrichxuaths/internal/ai"
	"vkstrichxuaths/internal/normalize"
)

// Field mô tả một trường dữ liệu cần trích xuất.
type Field struct {
	Name        string `json:"name"`        // tên hiển thị (tiếng Việt)
	Key         string `json:"key"`         // key JSON (snake_case, không dấu)
	Description string `json:"description"` // mô tả / quy tắc nhận diện
	Required    bool   `json:"required"`    // bắt buộc?
}

// RowResult là kết quả trích xuất 1 file PDF.
type RowResult struct {
	File string            `json:"file"` // tên file
	Path string            `json:"path"` // đường dẫn đầy đủ
	Data map[string]string `json:"data"` // key -> giá trị
	Raw  string            `json:"raw"`  // JSON thô model trả về (để kiểm tra)
	Err  string            `json:"err"`  // lỗi/cảnh báo
}

// DetectSystemPrompt là system prompt dùng cho việc AI đề xuất bộ trường.
const DetectSystemPrompt = `Bạn là chuyên gia phân tích hồ sơ, tài liệu hành chính và nghiệp vụ của các cơ quan, doanh nghiệp Việt Nam.
Nhiệm vụ: đọc một văn bản mẫu và đề xuất danh sách các trường thông tin quan trọng nên trích xuất từ loại tài liệu đó.
Chỉ trả về MỘT mảng JSON, mỗi phần tử có 3 thuộc tính:
  "name": tên trường hiển thị bằng tiếng Việt, ngắn gọn (ví dụ: "Tên chủ đầu tư");
  "key": khóa JSON viết thường không dấu, các từ nối bằng dấu gạch dưới (ví dụ: "ten_chu_dau_tu");
  "description": mô tả ngắn gọn ý nghĩa và gợi ý cách nhận diện giá trị trong văn bản.
Không thêm bất kỳ chữ giải thích nào ngoài mảng JSON.`

// BuildDetectUser dựng prompt nhập cho việc đề xuất schema.
func BuildDetectUser(sampleText string) string {
	return fmt.Sprintf(`VĂN BẢN MẪU:
-----
%s
-----
Hãy đề xuất từ 8 đến 15 trường thông tin quan trọng nên trích xuất từ loại tài liệu này.
Chỉ trả về mảng JSON theo đúng quy cách đã cho.`, TrimMiddle(sampleText, 6000))
}

// ParseFields phân tích JSON model trả về thành danh sách Field hợp lệ:
// key được chuẩn hoá, trùng key bị loại, thiếu key tự sinh từ tên.
func ParseFields(raw string) ([]Field, error) {
	var fields []Field
	if err := json.Unmarshal([]byte(raw), &fields); err != nil {
		// Model có thể bọc trong {"fields": [...]}
		var wrap struct {
			Fields []Field `json:"fields"`
		}
		if err2 := json.Unmarshal([]byte(raw), &wrap); err2 == nil && len(wrap.Fields) > 0 {
			fields = wrap.Fields
		} else {
			return nil, fmt.Errorf("JSON danh sách trường không hợp lệ: %w", err)
		}
	}
	out := make([]Field, 0, len(fields))
	seen := map[string]bool{}
	for _, f := range fields {
		f.Name = strings.TrimSpace(f.Name)
		if f.Name == "" {
			continue
		}
		if normalize.Key(f.Key) == "" {
			f.Key = normalize.Key(f.Name)
		} else {
			f.Key = normalize.Key(f.Key)
		}
		f.Description = strings.TrimSpace(f.Description)
		if seen[f.Key] {
			continue
		}
		seen[f.Key] = true
		out = append(out, f)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("AI không đề xuất được trường nào hợp lệ")
	}
	return out, nil
}

const extractSystem = `Bạn là hệ thống trích xuất dữ liệu từ hồ sơ, văn bản hành chính Việt Nam.
QUY TẮC BẮT BUỘC:
1. Chỉ dùng thông tin có trong văn bản. Tuyệt đối không bịa số liệu, ngày tháng, tên gọi.
2. Nếu văn bản không có thông tin cho một trường, đặt giá trị là chuỗi rỗng "".
3. Giữ nguyên định dạng gốc của giá trị (số tiền, ngày tháng, đơn vị, ký hiệu văn bản).
4. Nếu GHI CHÚ của người dùng yêu cầu cách lấy giá trị riêng, ưu tiên theo ghi chú.
5. Chỉ trả về MỘT đối tượng JSON chứa đúng các key được yêu cầu, không thêm key khác, không giải thích.`

// BuildExtractUser dựng prompt nhập cho một file PDF theo bộ trường đã chốt.
func BuildExtractUser(fields []Field, text, note string) string {
	var b strings.Builder
	b.WriteString("Các trường cần trích xuất:\n")
	for _, f := range fields {
		req := ""
		if f.Required {
			req = " (bắt buộc, cố gắng suy ra từ ngữ cảnh gần nhất)"
		}
		desc := ""
		if strings.TrimSpace(f.Description) != "" {
			desc = " — " + f.Description
		}
		b.WriteString(fmt.Sprintf("- %q, key %q%s%s\n", f.Name, normalize.Key(f.Key), desc, req))
	}
	if strings.TrimSpace(note) != "" {
		b.WriteString("\nGHI CHÚ / CHỈ ĐẠO CỦA NGƯỜI DÙNG (ưu tiên áp dụng):\n" + strings.TrimSpace(note) + "\n")
	}
	b.WriteString("\nVĂN BẢN TRÍCH TỪ PDF:\n-----\n")
	b.WriteString(TrimMiddle(text, 9000))
	b.WriteString("\n-----\nChỉ trả về đối tượng JSON với đúng các key trên.")
	return b.String()
}

// ParseRecord phân tích JSON một bản ghi: mọi giá trị về dạng string,
// key chuẩn hoá và lấp đầy các key còn thiếu bằng "".
func ParseRecord(raw string, fields []Field) (map[string]string, error) {
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return nil, fmt.Errorf("JSON bản ghi không hợp lệ: %w", err)
	}
	out := make(map[string]string, len(fields))
	for _, f := range fields {
		out[normalize.Key(f.Key)] = ""
	}
	for k, v := range m {
		out[normalize.Key(k)] = anyToString(v)
	}
	return out, nil
}

// anyToString chuyển giá trị JSON (string/number/bool/null) sang chuỗi hiển thị.
func anyToString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(t)
	case float64:
		// Hiển thị số nguyên tròn gọn, không có phần .0 thừa
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		if t {
			return "Có"
		}
		return "Không"
	default:
		b, err := json.Marshal(t)
		if err != nil {
			return fmt.Sprintf("%v", t)
		}
		return string(b)
	}
}

// ExtractOne trích xuất một file (đã có văn bản text) theo bộ trường.
func ExtractOne(fileName, text string, fields []Field, note string, eng *ai.Engine) RowResult {
	res := RowResult{File: fileName, Data: map[string]string{}}
	for _, f := range fields {
		res.Data[normalize.Key(f.Key)] = ""
	}
	if strings.TrimSpace(text) == "" {
		res.Err = "không có lớp văn bản để trích xuất (PDF ảnh scan?)"
		return res
	}
	if eng == nil || !eng.IsLoaded() {
		res.Err = ai.ErrNotLoaded.Error()
		return res
	}

	// FitUserText (v1.1.4): cắt theo ngân sách nCtx - maxTokens rồi xác minh
	// bằng tokenizer thật — file dài (vd. bảng giá nhiều trang) không còn gây
	// lỗi "prompt vượt quá giới hạn ngữ cảnh 4096". Cảnh báo rút gọn hiển thị
	// ở cột Ghi chú để người dùng biết kết quả dựa trên văn bản đã lược bớt.
	built := BuildExtractUser(fields, text, note)
	user := eng.FitUserText(extractSystem, built, 1200)
	if utf8.RuneCountInString(user) < utf8.RuneCountInString(built)*9/10 {
		res.Err = fmt.Sprintf("văn bản dài — đã rút gọn còn %d ký tự để vừa ngữ cảnh AI (giữ đầu + cuối); cân nhắc tách file nhỏ hơn nếu thiếu dữ liệu",
			utf8.RuneCountInString(user))
	}
	raw, err := eng.CompleteJSON(extractSystem, user, 1200)
	if err != nil {
		res.Err = err.Error()
		return res
	}
	res.Raw = raw
	rec, err := ParseRecord(raw, fields)
	if err != nil {
		res.Err = err.Error()
		return res
	}
	res.Data = rec
	return res
}

// TrimMiddle cắt bớt phần giữa văn bản để vừa token ngân sách,
// giữ phần đầu (thông tin thể thức) và phần cuối (chữ ký, số liệu tổng).
func TrimMiddle(s string, maxChars int) string {
	rs := []rune(strings.TrimSpace(s))
	if len(rs) <= maxChars {
		return string(rs)
	}
	const note = "\n...[đã lược bớt phần giữa]...\n"
	body := maxChars - len(note)
	if body < 100 {
		body = 100
	}
	head := body * 60 / 100
	tail := body - head
	return string(rs[:head]) + note + string(rs[len(rs)-tail:])
}
