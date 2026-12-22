// Package browser là Tab 3: Browser Agent điều khiển Chrome/Edge có sẵn trên máy
// (qua go-rod, không tải Chromium) để tự động điền dữ liệu lên cổng thông tin/biểu mẫu web.
// Vòng lặp: rút gọn DOM -> AI sinh 1 lệnh JSON (click/input/extract/done...) -> rod thực thi.
package browser

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"

	"vkstrichxuaths/internal/ai"
)

// Số phần tử DOM tối đa đưa vào prompt (để vừa ngữ cảnh của model 4B).
const maxElements = 120

// MaxSteps là số bước tối đa mỗi phiên chạy agent.
const MaxSteps = 20

// Action là một lệnh JSON mà AI sinh ra để điều khiển trình duyệt.
type Action struct {
	Type     string `json:"type"`     // click | input | extract | scroll | navigate | wait | done
	Index    int    `json:"index"`    // chỉ số phần tử trong danh sách DOM đã rút gọn
	Value    string `json:"value"`    // nội dung nhập / URL / kết luận cuối
	Selector string `json:"selector"` // CSS selector dùng cho lệnh extract
}

// Step là một bước đã thực thi, gửi về UI theo thời gian thực.
type Step struct {
	N        int    `json:"n"`        // số thứ tự bước
	URL      string `json:"url"`      // URL hiện tại
	Title    string `json:"title"`    // tiêu đề trang
	DOM      string `json:"dom"`      // DOM rút gọn đã gửi cho AI
	Thought  string `json:"thought"`  // giải thích ngắn của AI (nếu có)
	Action   Action `json:"action"`   // lệnh đã thực thi
	Result   string `json:"result"`   // kết quả thực thi
	Elements int    `json:"elements"` // số phần tử DOM đã gửi
	Err      string `json:"err"`      // lỗi (nếu có)
}

// Agent quản lý một phiên chạy tự động.
type Agent struct {
	mu      sync.Mutex
	running bool
	stopCh  chan struct{}
}

// New tạo agent rỗng.
func New() *Agent { return &Agent{} }

// IsRunning báo agent đang chạy hay không.
func (a *Agent) IsRunning() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.running
}

// Stop yêu cầu dừng phiên chạy (được xử lý ở cuối bước hiện tại).
func (a *Agent) Stop() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.stopCh != nil {
		select {
		case <-a.stopCh: // đã đóng rồi
		default:
			close(a.stopCh)
		}
	}
}

// jsSummarize rút gọn DOM: chỉ lấy các phần tử tương tác đang hiển thị,
// mỗi phần tử một dòng gọn để tiết kiệm token cho model 4B.
var jsSummarize = `(() => {
  const sel = 'a,button,input,select,textarea,[role="button"],[onclick],summary,[contenteditable="true"]';
  const els = [...document.querySelectorAll(sel)];
  const out = [];
  for (let i = 0; i < els.length && out.length < ` + fmt.Sprint(maxElements) + `; i++) {
    const el = els[i];
    const r = el.getBoundingClientRect();
    if (r.width <= 0 || r.height <= 0) continue;
    const style = getComputedStyle(el);
    if (style.visibility === 'hidden' || style.display === 'none') continue;
    const txt = (el.innerText || el.getAttribute('aria-label') || '').replace(/\s+/g, ' ').trim().slice(0, 60);
    out.push({
      i,
      t: el.tagName.toLowerCase(),
      ty: el.type || '',
      id: el.id ? el.id.slice(0, 40) : '',
      n: el.name ? el.name.slice(0, 40) : '',
      ph: el.placeholder ? el.placeholder.slice(0, 40) : '',
      x: txt,
      v: el.value ? String(el.value).slice(0, 40) : ''
    });
  }
  return JSON.stringify({
    title: document.title,
    url: location.href,
    text: (document.body.innerText || '').replace(/\s+/g, ' ').replace(/\n/g, ' ').slice(0, 1500),
    els: out
  });
})()`

const systemPrompt = `Bạn là Browser Agent điều khiển trình duyệt web bằng lệnh JSON, phục vụ tự động điền dữ liệu lên cổng thông tin/biểu mẫu của cơ quan, doanh nghiệp Việt Nam.
Mỗi lượt bạn nhận: MỤC TIÊU, LỊCH SỬ CÁC BƯỚC ĐÃ LÀM, và DOM rút gọn của trang hiện tại (mỗi phần tử có chỉ số "i").
Hãy trả về MỘT đối tượng JSON duy nhất (không giải thích ngoài JSON) gồm:
  {"type":"click","index":<chỉ số phần tử>}          // bấm nút/liên kết
  {"type":"input","index":<i>,"value":"nội dung"}    // điền text vào ô input/textarea/select (select dùng value trùng option)
  {"type":"extract","selector":"css selector"}       // bóc tách text theo CSS selector (để lấy dữ liệu về)
  {"type":"scroll","value":"down|up"}                // cuộn trang tìm thêm biểu mẫu
  {"type":"navigate","value":"URL"}                  // mở URL khác
  {"type":"wait","value":"1"}                        // chờ trang xử lý (giây)
  {"type":"done","value":"tóm tắt kết quả"}          // đã hoàn thành mục tiêu
Quy tắc:
- Chỉ dùng chỉ số "i" có trong danh sách DOM.
- Ưu tiên điền lần lượt các trường biểu mẫu rồi bấm nút Gửi/Submit.
- Nếu trang đang tải/chưa có biểu mẫu, dùng wait hoặc scroll.
- Khi mục tiêu hoàn thành (đã gửi biểu mẫu hoặc lấy được dữ liệu), trả done với kết quả.`

// Run chạy phiên tự động hoá: mở URL, lặp [rút gọn DOM -> AI -> thực thi].
// onStep được gọi sau mỗi bước để UI cập nhật theo thời gian thực.
func (a *Agent) Run(url, goal string, eng *ai.Engine, onStep func(Step)) error {
	a.mu.Lock()
	if a.running {
		a.mu.Unlock()
		return errors.New("phiên tự động hoá đang chạy")
	}
	a.running = true
	a.stopCh = make(chan struct{})
	stop := a.stopCh
	a.mu.Unlock()

	defer func() {
		a.mu.Lock()
		a.running = false
		a.mu.Unlock()
	}()

	if eng == nil || !eng.IsLoaded() {
		return ai.ErrNotLoaded
	}
	if strings.TrimSpace(url) == "" {
		return errors.New("chưa nhập URL")
	}
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		url = "https://" + url
	}

	// Dùng Chrome/Edge có sẵn trên máy: launcher.LookPath() tìm trong registry và
	// các đường dẫn chuẩn. Nếu không thấy thì báo lỗi — KHÔNG tải Chromium về.
	bin, ok := launcher.LookPath()
	if !ok || bin == "" {
		return errors.New("không tìm thấy Chrome/Edge trên máy. Windows 10/11 luôn có Edge — hãy kiểm tra lại cài đặt trình duyệt")
	}

	l := launcher.New().Bin(bin).Headless(false) // có giao diện để người dùng quan sát
	u, err := l.Launch()
	if err != nil {
		return fmt.Errorf("không khởi động được trình duyệt: %w", err)
	}

	b := rod.New().ControlURL(u)
	if err := b.Connect(); err != nil {
		return fmt.Errorf("không kết nối được trình duyệt: %w", err)
	}
	defer func() { _ = b.Close() }()

	page, err := b.Page(proto.TargetCreateTarget{URL: url})
	if err != nil {
		return fmt.Errorf("không mở được trang %s: %w", url, err)
	}
	p := page.Timeout(60 * time.Second)
	_ = p.WaitStable(600 * time.Millisecond)

	var history []string
	for step := 1; step <= MaxSteps; step++ {
		// kiểm tra yêu cầu dừng
		select {
		case <-stop:
			if onStep != nil {
				onStep(Step{N: step, Err: "đã dừng theo yêu cầu người dùng"})
			}
			return nil
		default:
		}

		// 1) Rút gọn DOM
		domJSON, nEls := summarizePage(p)
		st := Step{N: step, DOM: domJSON, Elements: nEls}
		var dom struct {
			Title string `json:"title"`
			URL   string `json:"url"`
		}
		_ = json.Unmarshal([]byte(domJSON), &dom)
		st.Title = dom.Title
		st.URL = dom.URL

		// 2) AI sinh lệnh
		user := fmt.Sprintf("MỤC TIÊU:\n%s\n\nLỊCH SỬ CÁC BƯỚC ĐÃ LÀM:\n%s\n\nDOM HIỆN TẠI (trích xuất):\n%s",
			goal, strings.Join(history, "\n"), domJSON)
		resp, err := eng.CompleteJSON(systemPrompt, user, 350)
		if err != nil {
			st.Err = err.Error()
			if onStep != nil {
				onStep(st)
			}
			return fmt.Errorf("AI lỗi ở bước %d: %w", step, err)
		}
		var act Action
		if err := json.Unmarshal([]byte(resp), &act); err != nil {
			st.Err = "JSON lệnh không hợp lệ: " + resp
			if onStep != nil {
				onStep(st)
			}
			continue
		}
		act.Type = strings.ToLower(strings.TrimSpace(act.Type))
		st.Action = act

		// 3) Thực thi
		res := execute(p, act)
		st.Result = res
		history = append(history, fmt.Sprintf("Bước %d: %s(index=%d, value=%q) -> %s", step, act.Type, act.Index, truncate(act.Value, 60), truncate(res, 120)))
		if len(history) > 6 {
			history = history[len(history)-6:]
		}

		if onStep != nil {
			onStep(st)
		}
		if act.Type == "done" {
			return nil
		}
	}
	return fmt.Errorf("đã đạt giới hạn %d bước mà chưa hoàn thành mục tiêu", MaxSteps)
}

// summarizePage chạy JS rút gọn DOM, trả JSON string + số phần tử.
func summarizePage(p *rod.Page) (string, int) {
	res, err := p.Eval(jsSummarize)
	if err != nil || res == nil {
		return `{"title":"","url":"","text":"","els":[]}`, 0
	}
	s := res.Value.Str()
	if s == "" {
		return `{"title":"","url":"","text":"","els":[]}`, 0
	}
	// đếm số phần tử để hiển thị
	n := 0
	var probe struct {
		Els []json.RawMessage `json:"els"`
	}
	_ = json.Unmarshal([]byte(s), &probe)
	n = len(probe.Els)
	return s, n
}

// execute thực thi một Action trên trang.
func execute(p *rod.Page, act Action) string {
	switch act.Type {
	case "click":
		js := fmt.Sprintf(`((idx) => {
			const sel = 'a,button,input,select,textarea,[role="button"],[onclick],summary,[contenteditable="true"]';
			const el = [...document.querySelectorAll(sel)][idx];
			if (!el) return 'LỖI: không thấy phần tử index=' + idx;
			el.scrollIntoView({block: 'center'});
			el.click();
			return 'ĐÃ BẤM: ' + (el.innerText || el.value || el.tagName).toString().slice(0, 60);
		})(%d)`, act.Index)
		return evalString(p, js)

	case "input":
		val, _ := json.Marshal(act.Value)
		js := fmt.Sprintf(`((idx, val) => {
			const sel = 'a,button,input,select,textarea,[role="button"],[onclick],summary,[contenteditable="true"]';
			const el = [...document.querySelectorAll(sel)][idx];
			if (!el) return 'LỖI: không thấy phần tử index=' + idx;
			el.scrollIntoView({block: 'center'});
			el.focus();
			if (el.tagName === 'SELECT') {
				[...el.options].forEach(o => { if (o.text.trim() === String(val).trim() || o.value === String(val)) { el.value = o.value; } });
				el.dispatchEvent(new Event('change', {bubbles: true}));
			} else if (el.isContentEditable) {
				el.textContent = String(val);
				el.dispatchEvent(new Event('input', {bubbles: true}));
			} else {
				const proto = el.tagName === 'TEXTAREA' ? window.HTMLTextAreaElement.prototype : window.HTMLInputElement.prototype;
				const setter = Object.getOwnPropertyDescriptor(proto, 'value').set;
				setter.call(el, String(val));
				el.dispatchEvent(new Event('input', {bubbles: true}));
				el.dispatchEvent(new Event('change', {bubbles: true}));
			}
			return 'ĐÃ ĐIỀN: ' + String(val).slice(0, 60);
		})(%d, %s)`, act.Index, string(val))
		return evalString(p, js)

	case "extract":
		if act.Selector != "" {
			sel, _ := json.Marshal(act.Selector)
			js := fmt.Sprintf(`((sel) => {
				const els = [...document.querySelectorAll(sel)];
				return els.map(e => e.innerText || e.value || '').join('\n').slice(0, 4000) || 'KHÔNG CÓ DỮ LIỆU';
			})(%s)`, string(sel))
			return evalString(p, js)
		}
		return evalString(p, `(() => (document.body.innerText || '').replace(/\s+/g, ' ').slice(0, 3000))()`)

	case "scroll":
		dir := "600"
		if strings.EqualFold(act.Value, "up") {
			dir = "-600"
		}
		return evalString(p, fmt.Sprintf(`(() => { window.scrollBy(0, %s); return 'ĐÃ CUỘN'; })()`, dir))

	case "navigate":
		if act.Value == "" {
			return "LỖI: thiếu URL"
		}
		if err := p.Navigate(act.Value); err != nil {
			return "LỖI điều hướng: " + err.Error()
		}
		_ = p.WaitStable(600 * time.Millisecond)
		return "ĐÃ MỞ: " + act.Value

	case "wait":
		secs := 1
		if act.Value != "" {
			fmt.Sscanf(act.Value, "%d", &secs)
		}
		if secs < 1 || secs > 10 {
			secs = 1
		}
		time.Sleep(time.Duration(secs) * time.Second)
		return fmt.Sprintf("ĐÃ CHỜ %d GIÂY", secs)

	case "done":
		return "HOÀN THÀNH: " + act.Value

	default:
		return fmt.Sprintf("LỆNH KHÔNG HỢP LỆ: %q", act.Type)
	}
}

// evalString chạy JS và lấy kết quả dạng chuỗi.
func evalString(p *rod.Page, js string) string {
	res, err := p.Eval(js)
	if err != nil {
		return "LỖI thực thi: " + err.Error()
	}
	if res == nil {
		return ""
	}
	return res.Value.Str()
}

func truncate(s string, n int) string {
	rs := []rune(s)
	if len(rs) <= n {
		return s
	}
	return string(rs[:n]) + "..."
}
