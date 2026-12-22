// Package docgen là phần cốt lõi của Tab 2:
//   - Quét biến {{...}} trong file mẫu .docx người dùng import.
//   - Gọi AI (Qwen, temperature 0.3) suy luận và viết nội dung hành chính chuẩn
//     cho từng biến dựa trên dữ liệu PDF đã trích xuất + ghi chú của người dùng.
//   - Xuất file .docx mới giữ nguyên 100% định dạng mẫu (qua package docx).
package docgen

import (
	"fmt"
	"strings"

	"vkstrichxuaths/internal/ai"
	"vkstrichxuaths/internal/docx"
	"vkstrichxuaths/internal/normalize"
)

// VarInfo mô tả một biến giữ chỗ trong mẫu.
type VarInfo struct {
	Name    string `json:"name"`    // tên biến chuẩn hoá
	Count   int    `json:"count"`   // số lần xuất hiện
	Context string `json:"context"` // ngữ cảnh xuất hiện trong mẫu
}

// ScanTemplate quét toàn bộ biến {{...}} của file mẫu .docx.
func ScanTemplate(path string) ([]VarInfo, error) {
	t, err := docx.Load(path)
	if err != nil {
		return nil, err
	}
	raw := t.Scan()
	out := make([]VarInfo, 0, len(raw))
	for _, v := range raw {
		out = append(out, VarInfo{Name: v.Name, Count: v.Count, Context: v.Context})
	}
	return out, nil
}

const composeSystem = `Bạn là chuyên gia soạn thảo văn bản hành chính của cơ quan nhà nước và doanh nghiệp Việt Nam,
am hiểu thể thức kỹ thuật trình bày văn bản theo Nghị định 30/2020/NĐ-CP.
Nhiệm vụ: viết nội dung thay thế cho từng biến giữ chỗ trong mẫu văn bản (tờ trình, báo cáo, quyết định...),
dựa trên dữ liệu hồ sơ đã trích xuất từ PDF và ghi chú/chỉ đạo của người dùng.
YÊU CẦU:
- Viết tiếng Việt, văn phong hành chính trang trọng, câu chữ logic, mạch lạc, đúng chuẩn mực.
- Bám sát sự thật trong dữ liệu; không bịa số liệu, tên gọi, ngày tháng; nếu thiếu dữ liệu thì diễn đạt trung tính (ví dụ: "theo hồ sơ kèm theo", "số liệu đang được thống kê").
- Không dùng Markdown, không đánh dấu đầu dòng/bullet, không in đậm, không chèn ký tự đặc biệt, không giải thích, không trích lại đề bài.
- Độ dài phù hợp với vai trò của biến trong mẫu (1 câu đến tối đa 1 đoạn ngắn trừ khi ghi chú yêu cầu khác).
- Chỉ trả về nội dung văn bản thay thế cho biến được yêu cầu.`

// GenerateValues gọi AI soạn nội dung cho các biến còn trống trong mẫu.
//   - dataJSON: dữ liệu hồ sơ đã trích xuất ở Tab 1 (chuỗi JSON, có thể rỗng).
//   - note: ghi chú/chỉ đạo ngắn của người dùng.
//   - vars: danh sách biến quét được từ mẫu.
//   - existing: giá trị người dùng đã nhập/AI đã viết (giữ nguyên, không ghi đè).
//   - progress: gọi sau mỗi biến (đã soạn xong thứ i trên tổng n biến).
//
// Trả về map key chuẩn hoá -> nội dung.
func GenerateValues(eng *ai.Engine, dataJSON, note string, vars []VarInfo, existing map[string]string, progress func(done, total int, name string)) (map[string]string, error) {
	if eng == nil || !eng.IsLoaded() {
		return nil, ai.ErrNotLoaded
	}
	values := map[string]string{}
	for k, v := range existing {
		values[normalize.Key(k)] = v
	}

	total := len(vars)
	for _, v := range vars {
		key := normalize.Key(v.Name)
		if key == "" {
			continue
		}
		if strings.TrimSpace(values[key]) != "" {
			if progress != nil {
				progress(doneCount(values, vars), total, v.Name)
			}
			continue
		}

		ctx := v.Context
		if len([]rune(ctx)) > 300 {
			ctx = string([]rune(ctx)[:300]) + "..."
		}

		var b strings.Builder
		if strings.TrimSpace(dataJSON) != "" {
			b.WriteString("DỮ LIỆU HỒ SƠ (trích xuất từ PDF):\n")
			b.WriteString(TrimData(dataJSON, 6000))
			b.WriteString("\n\n")
		}
		if strings.TrimSpace(note) != "" {
			b.WriteString("GHI CHÚ / CHỈ ĐẠO CỦA NGƯỜI DÙNG:\n" + strings.TrimSpace(note) + "\n\n")
		}
		b.WriteString(fmt.Sprintf("MẪU VĂN BẢN (.docx) chứa biến {{%s}} xuất hiện %d lần.\n", v.Name, v.Count))
		if ctx != "" {
			b.WriteString("Ngữ cảnh xung quanh biến trong mẫu: \"..." + ctx + "...\"\n\n")
		}
		b.WriteString(fmt.Sprintf("Hãy viết nội dung thay thế cho biến {{%s}} theo yêu cầu ở trên.", v.Name))

		out, err := eng.Compose(composeSystem, b.String(), 800)
		if err != nil {
			return nil, fmt.Errorf("lỗi khi soạn biến {{%s}}: %w", v.Name, err)
		}
		values[key] = strings.TrimSpace(out)
		if progress != nil {
			progress(doneCount(values, vars), total, v.Name)
		}
	}
	return values, nil
}

func doneCount(values map[string]string, vars []VarInfo) int {
	n := 0
	for _, v := range vars {
		if strings.TrimSpace(values[normalize.Key(v.Name)]) != "" {
			n++
		}
	}
	return n
}

// TrimData cắt bớt dữ liệu JSON nếu quá dài (giữ phần đầu chứa thông tin chính).
func TrimData(s string, maxChars int) string {
	rs := []rune(s)
	if len(rs) <= maxChars {
		return s
	}
	return string(rs[:maxChars]) + "\n...[đã lược bớt]..."
}

// Render thay các biến bằng values và xuất file .docx mới giữ nguyên định dạng.
func Render(templatePath, outPath string, values map[string]string) error {
	return RenderEx(templatePath, outPath, values, nil)
}

// RenderEx như Render nhưng kèm danh sách biến bị xóa: biến trong deleted được
// thay bằng chuỗi rỗng và đoạn văn trở nên trống chứa nó bị gỡ bỏ hẳn khỏi file
// xuất (người dùng chọn "biến nào không cần thì xóa đi" ở giao diện).
func RenderEx(templatePath, outPath string, values map[string]string, deleted []string) error {
	nv := make(map[string]string, len(values))
	for k, v := range values {
		nv[normalize.Key(k)] = v
	}
	del := make(map[string]bool, len(deleted))
	for _, k := range deleted {
		if k = normalize.Key(k); k != "" {
			del[k] = true
		}
	}
	_, err := docx.ProcessTemplateEx(templatePath, outPath, nv, del)
	return err
}

// PreviewTemplate phân tích cấu trúc trang của mẫu .docx để giao diện vẽ
// khung xem trước dạng Word (canh lề, đậm/nghiêng, cỡ chữ, bảng biểu...).
func PreviewTemplate(path string) (*docx.PreviewDoc, error) {
	t, err := docx.Load(path)
	if err != nil {
		return nil, err
	}
	return t.Preview(), nil
}
