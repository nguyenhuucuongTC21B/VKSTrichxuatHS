// Package ai đóng gói llama.cpp qua binding purego yzma (không cần CGO),
// nạp model GGUF (Qwen3/Qwen2.5) theo định dạng ChatML và cung cấp 2 chế độ:
//   - Chế độ ép JSON (temperature thấp 0.1) phục vụ trích xuất trường dữ liệu.
//   - Chế độ suy luận soạn thảo văn bản hành chính (temperature 0.3).
package ai

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"

	"github.com/hybridgroup/yzma/pkg/llama"
)

// Nhiệt độ mặc định theo yêu cầu thiết kế:
//   - Trích xuất JSON: 0.1 để đầu ra ổn định, bám sát dữ liệu.
//   - Soạn thảo văn bản: 0.3 để văn phong tự nhiên mà vẫn trung thực.
const (
	TempExtract = 0.1
	TempCompose = 0.3
)

// ErrNotLoaded trả về khi gọi suy luận nhưng model chưa được nạp.
var ErrNotLoaded = errors.New("model AI chưa được nạp (hãy tải model GGUF và nhấn tải model)")

// Options là tham số tối ưu cho máy 8GB RAM, CPU AVX2, tự offload GPU nếu có.
type Options struct {
	ModelPath  string // đường dẫn file .gguf
	NCtx       int    // số token ngữ cảnh (mặc định 4096)
	NThreads   int    // số luồng CPU (mặc định min(6, NumCPU))
	NGpuLayers int32  // số layer đẩy lên GPU (99 = offload tối đa nếu có GPU)
	Seed       uint32 // seed sampling
}

// DefaultOptions trả về cấu hình an toàn cho máy 8GB RAM.
// NGpuLayers = 99: nếu máy có GPU (backend Vulkan/CUDA được đóng gói trong libs)
// llama.cpp sẽ tự offload; nếu không có GPU thì bỏ qua và chạy CPU.
func DefaultOptions(modelPath string) Options {
	return Options{
		ModelPath:  modelPath,
		NCtx:       4096,
		NThreads:   defaultThreads(),
		NGpuLayers: 99,
		Seed:       llama.DefaultSeed,
	}
}

func defaultThreads() int {
	n := runtime.NumCPU()
	if n > 6 {
		n = 6 // giữ 2 luồng cho Windows để giao diện mượt trên máy 4-8 core
	}
	if n < 2 {
		n = 2
	}
	return n
}

// Engine quản lý vòng đời model và thực hiện suy luận tuần tự (thread-safe).
type Engine struct {
	mu        sync.Mutex
	loaded    bool
	model     llama.Model
	ctx       llama.Context
	vocab     llama.Vocab
	nCtx      int
	nThreads  int
	gpuLayers int32
	modelPath string
}

// NewEngine tạo engine rỗng (chưa nạp model).
func NewEngine() *Engine { return &Engine{} }

// Load nạp thư viện llama.cpp (libDir chứa llama.dll/ggml.dll...) và model GGUF.
// Model đọc qua mmap (LoadModeMmap) để tiết kiệm RAM trên máy 8GB.
func (e *Engine) Load(libDir string, opts Options) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.loaded {
		return nil
	}
	if libDir == "" {
		return fmt.Errorf("chưa có thư viện llama.cpp: DLL chưa được giải nén hoặc chưa đóng gói vào exe")
	}

	// QUAN TRỌNG: llama.Load() phải chạy ĐẦU TIÊN — nó resolve các con trỏ hàm
	// ffi (bao gồm llama_log_set). Gọi LogSet trước Load sẽ gọi ffi.Fun chưa
	// prepare → SIGSEGV giết process ngay khi khởi động (cửa sổ không kịp hiện).
	if err := llama.Load(libDir); err != nil {
		return fmt.Errorf("không nạp được thư viện llama.cpp từ %s: %w", libDir, err)
	}
	if err := llama.Init(); err != nil {
		return fmt.Errorf("khởi tạo backend ggml lỗi: %w", err)
	}

	// Tắt log của llama.cpp để không hiện cửa sổ console rối trên GUI.
	// Chỉ gọi sau khi Load() đã resolve xong llama_log_set.
	llama.LogSet(llama.LogSilent())

	mp := llama.ModelDefaultParams()
	mp.NGpuLayers = opts.NGpuLayers
	mp.LoadMode = llama.LoadModeMmap // đọc model qua mmap: RAM thấp, khởi động nhanh

	model, err := llama.ModelLoadFromFile(opts.ModelPath, mp)
	if err != nil {
		return fmt.Errorf("không nạp được model GGUF %s: %w", opts.ModelPath, err)
	}

	threads := opts.NThreads
	if threads <= 0 {
		threads = defaultThreads()
	}
	nCtx := opts.NCtx
	if nCtx <= 0 {
		nCtx = 4096
	}

	cp := llama.ContextDefaultParams()
	cp.NCtx = uint32(nCtx)
	cp.NThreads = int32(threads)
	cp.NThreadsBatch = int32(threads)

	ctx, err := llama.InitFromModel(model, cp)
	if err != nil {
		_ = llama.ModelFree(model)
		return fmt.Errorf("khởi tạo context lỗi: %w", err)
	}

	e.model = model
	e.ctx = ctx
	e.vocab = llama.ModelGetVocab(model)
	e.loaded = true
	e.nCtx = nCtx
	e.nThreads = threads
	e.gpuLayers = opts.NGpuLayers
	e.modelPath = opts.ModelPath
	return nil
}

// Unload giải phóng model/context để trả RAM về hệ thống.
func (e *Engine) Unload() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.loaded {
		return nil
	}
	_ = llama.Free(e.ctx)
	_ = llama.ModelFree(e.model)
	llama.Close()
	e.loaded = false
	e.model = llama.Model(0)
	e.ctx = llama.Context(0)
	return nil
}

// IsLoaded báo model đã sẵn sàng chưa.
func (e *Engine) IsLoaded() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.loaded
}

// Info trả về thông tin model đang nạp.
func (e *Engine) Info() (modelPath string, nCtx, nThreads int, gpuLayers int32) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.modelPath, e.nCtx, e.nThreads, e.gpuLayers
}

// StreamFn được gọi sau mỗi token sinh ra: piece là đoạn mới, full là toàn bộ.
type StreamFn func(piece, full string)

// buildChatML dựng prompt theo định dạng ChatML chuẩn của dòng Qwen:
//
//	<|im_start|>system\n...<|im_end|>\n<|im_start|>user\n...<|im_end|>\n<|im_start|>assistant\n
func buildChatML(system, user string) string {
	var b strings.Builder
	if strings.TrimSpace(system) != "" {
		b.WriteString("<|im_start|>system\n")
		b.WriteString(strings.TrimSpace(system))
		b.WriteString("<|im_end|>\n")
	}
	b.WriteString("<|im_start|>user\n")
	b.WriteString(user)
	b.WriteString("<|im_end|>\n<|im_start|>assistant\n")
	return b.String()
}

// chat là vòng lặp suy luận chung: tokenize prompt ChatML, decode prompt,
// sau đó sample token từng bước cho đến khi gặp EOG/hết token/dừng theo chuỗi.
func (e *Engine) chat(system, user string, maxTokens int, temp float32, stops []string, cb StreamFn) (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.loaded {
		return "", ErrNotLoaded
	}

	// Xóa KV cache của lần suy luận trước (một ngữ cảnh dùng cho 1 lượt chat).
	if mem, err := llama.GetMemory(e.ctx); err == nil {
		_ = llama.MemoryClear(mem, true)
	}

	prompt := buildChatML(system, user)
	tokens := llama.Tokenize(e.vocab, prompt, false, true) // parseSpecial=true để dịch các thẻ <|im_start|>/<|im_end|>
	if len(tokens) == 0 {
		return "", errors.New("prompt rỗng sau khi tokenize")
	}
	budget := e.nCtx - maxTokens - 16
	if budget < 128 {
		budget = 128
	}
	if len(tokens) > budget {
		return "", fmt.Errorf("prompt dài %d tokens vượt quá giới hạn ngữ cảnh %d (hãy giảm dữ liệu đầu vào)", len(tokens), e.nCtx)
	}

	sampler := llama.SamplerChainInit(llama.SamplerChainDefaultParams())
	defer llama.SamplerFree(sampler)
	if temp <= 0.01 {
		llama.SamplerChainAdd(sampler, llama.SamplerInitGreedy())
	} else {
		llama.SamplerChainAdd(sampler, llama.SamplerInitTemp(temp))
		llama.SamplerChainAdd(sampler, llama.SamplerInitTopP(0.9, 1))
		llama.SamplerChainAdd(sampler, llama.SamplerInitDist(llama.DefaultSeed))
	}

	var out strings.Builder
	batch := llama.BatchGetOne(tokens)
	for i := 0; i < maxTokens; i++ {
		if _, err := llama.Decode(e.ctx, batch); err != nil {
			return out.String(), fmt.Errorf("lỗi decode: %w", err)
		}
		tok := llama.SamplerSample(sampler, e.ctx, -1)
		if llama.VocabIsEOG(e.vocab, tok) {
			break // gặp <|im_end|> hoặc EOS/EOT của model
		}
		buf := make([]byte, 96)
		n := llama.TokenToPiece(e.vocab, tok, buf, 0, true)
		if n > 0 {
			piece := string(buf[:n])
			out.WriteString(piece)
			if cb != nil {
				cb(piece, out.String())
			}
			if matchStop(out.String(), stops) {
				break
			}
		}
		batch = llama.BatchGetOne([]llama.Token{tok})
	}
	return CleanOutput(out.String()), nil
}

// matchStop kiểm tra chuỗi kết thúc tùy chọn.
func matchStop(s string, stops []string) bool {
	for _, st := range stops {
		if st != "" && strings.Contains(s, st) {
			return true
		}
	}
	return false
}

// FitUserText cắt bớt phần dữ liệu (tham số user) nếu prompt vượt quá ngữ cảnh,
// giữ lại phần đầu (thường chứa yêu cầu) và chèn ghi chú đã cắt.
// Trả về chuỗi user đã phù hợp để bỏ vào ChatML với maxTokens token dự trữ cho kết quả.
func (e *Engine) FitUserText(system, user string, maxTokens int) string {
	e.mu.Lock()
	nCtx := e.nCtx
	loaded := e.loaded
	e.mu.Unlock()
	if !loaded {
		return user
	}
	limit := nCtx - maxTokens - 64
	if limit < 256 {
		limit = 256
	}
	// Ước lượng thô: tiếng Việt ~3.2 ký tự/token với tokenizer Qwen.
	maxChars := limit * 3
	if len([]rune(user)) <= maxChars {
		return user
	}
	cut := []rune(user)[:maxChars]
	// cắt tại ranh giới dòng để không gãy giữa câu
	if i := strings.LastIndex(string(cut), "\n"); i > maxChars/2 {
		cut = cut[:i]
	}
	return string(cut) + "\n...(đã cắt bớt phần dữ liệu vượt quá giới hạn ngữ cảnh)"
}

// CompleteJSON gọi suy luận ở chế độ ép JSON (temperature 0.1).
// System prompt nên yêu cầu model chỉ trả JSON; hàm tự tách phần JSON hợp lệ
// khỏi văn bản trả lời, và thử lại tối đa 1 lần nếu parse lỗi.
func (e *Engine) CompleteJSON(system, user string, maxTokens int) (string, error) {
	if system == "" {
		system = "Bạn là hệ thống trích xuất dữ liệu. Chỉ trả về JSON hợp lệ, không giải thích thêm."
	}
	raw, err := e.chat(system, user+"\n/no_think", maxTokens, TempExtract, nil, nil)
	if err == nil {
		if js, ok := ExtractJSON(raw); ok {
			return js, nil
		}
	}
	// Thử lại 1 lần với yêu cầu chặt hơn.
	raw2, err2 := e.chat(
		system+"\nLƯU Ý BẮT BUỘC: nội dung trả lời phải là JSON thuần, bắt đầu bằng { hoặc [ và kết thúc bằng } hoặc ].",
		user+"\n/no_think\nTrả về ĐÚNG định dạng JSON như đã yêu cầu, không thêm chữ nào khác.",
		maxTokens, 0.05, nil, nil)
	if err2 != nil {
		if err != nil {
			return "", err
		}
		return "", err2
	}
	if js, ok := ExtractJSON(raw2); ok {
		return js, nil
	}
	return "", fmt.Errorf("model không trả về JSON hợp lệ: %.200s", raw2)
}

// Compose gọi suy luận ở chế độ soạn thảo văn bản (temperature 0.3) —
// dùng cho viết báo cáo, tờ trình, quyết định theo mẫu .docx.
func (e *Engine) Compose(system, user string, maxTokens int) (string, error) {
	return e.chat(system, user+"\n/no_think", maxTokens, TempCompose, nil, nil)
}

// ComposeStream giống Compose nhưng có callback stream từng token.
func (e *Engine) ComposeStream(system, user string, maxTokens int, cb StreamFn) (string, error) {
	return e.chat(system, user+"\n/no_think", maxTokens, TempCompose, nil, cb)
}

// ChatRaw gọi suy luận tự do với temperature và chuỗi dừng tùy chọn.
func (e *Engine) ChatRaw(system, user string, maxTokens int, temp float32, stops []string) (string, error) {
	return e.chat(system, user, maxTokens, temp, stops, nil)
}
