package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"vkstrichxuaths/internal/ai"
	"vkstrichxuaths/internal/browser"
	"vkstrichxuaths/internal/docgen"
	"vkstrichxuaths/internal/docx"
	"vkstrichxuaths/internal/extractor"
	"vkstrichxuaths/internal/normalize"
	"vkstrichxuaths/internal/ocr"
	"vkstrichxuaths/internal/pdf"
	"vkstrichxuaths/internal/pdfscan"
	"vkstrichxuaths/internal/report"
	"vkstrichxuaths/internal/vi"
)

// ViocrInfo là trạng thái engine OCR viocr (alias của ocr.Info).
type ViocrInfo = ocr.Info

// ModelStatus là trạng thái AI engine gửi về giao diện.
type ModelStatus struct {
	LibsEmbedded bool   `json:"libsEmbedded"` // exe có nhúng DLL llama.cpp không
	LibsDir      string `json:"libsDir"`      // thư mục DLL đã giải nén
	LibsMessage  string `json:"libsMessage"`  // lỗi DLL (nếu có)
	ModelPath    string `json:"modelPath"`    // file .gguf phát hiện được
	ModelFound   bool   `json:"modelFound"`
	Loaded       bool   `json:"loaded"`   // model đã nạp xong
	Loading      bool   `json:"loading"`  // đang nạp
	Message      string `json:"message"`  // lỗi nạp model (nếu có)
	NCtx         int    `json:"nCtx"`     // ngữ cảnh
	NThreads     int    `json:"nThreads"` // số luồng
	GpuLayers    int32  `json:"gpuLayers"`
	Version      string `json:"version"` // phiên bản ứng dụng
}

// PdfMeta là thông tin 1 file PDF đã chọn (gửi về UI, không kèm toàn bộ text).
type PdfMeta struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	NumPages  int    `json:"numPages"`
	TextLen   int    `json:"textLen"`
	IsScanned bool   `json:"isScanned"`
	Err       string `json:"err"`
}

// TemplateInfo là thông tin mẫu .docx đã import ở Tab 2.
type TemplateInfo struct {
	Path string           `json:"path"`
	Name string           `json:"name"`
	Vars []docgen.VarInfo `json:"vars"`
}

// App là tầng bindings: mọi method public được gọi trực tiếp từ JavaScript
// qua window.go.main.App.<method>.
type App struct {
	ctx    context.Context
	engine *ai.Engine
	agent  *browser.Agent

	mu        sync.Mutex
	libsDir   string
	libsErr   string
	loading   bool
	loadErr   string
	modelPath string

	docs map[string]*pdf.Document

	extracting bool
	lastRows   []extractor.RowResult

	browserRunning bool

	viocr      ocr.Info                    // engine OCR tìm thấy lần gần nhất
	ocrRunning bool
	ocrPages   map[string][]ocr.PageResult // nội dung OCR đã nhận dạng, theo path PDF
}

// NewApp khởi tạo ứng dụng.
func NewApp() *App {
	return &App{
		engine:   ai.NewEngine(),
		agent:    browser.New(),
		docs:     map[string]*pdf.Document{},
		ocrPages: map[string][]ocr.PageResult{},
	}
}

// startup được Wails gọi khi cửa sổ khởi tạo xong.
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	log.Printf("boot: OnStartup — bắt đầu khởi tạo AI nền")
	go a.bootAI() // giải nén DLL + tự nạp model trong nền để cửa sổ hiện ngay
}

// shutdown giải phóng model khi thoát ứng dụng.
func (a *App) shutdown(ctx context.Context) {
	_ = a.engine.Unload()
}

// bootAI: giải nén DLL llama.cpp ra %LOCALAPPDATA% (lần đầu) rồi tự nạp model
// nằm cạnh file exe (nếu có). Toàn bộ tiến trình phát sự kiện "ai:status".
// recover đảm bảo mọi panic trong khởi tạo AI đều ghi vào log và báo ra UI
// thay vì làm chết cả process (trước đây cửa sổ đóng im lặng khi lỗi ffi).
func (a *App) bootAI() {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("PANIC bootAI: %v\n%s", r, debug.Stack())
			a.emitStatus("Lỗi khởi động AI: " + fmt.Sprint(r))
		}
	}()

	log.Printf("bootAI: giải nén thư viện llama.cpp...")
	a.emitStatus("Đang giải nén thư viện llama.cpp...")
	dir, err := ai.EnsureLibraries()
	a.mu.Lock()
	a.libsDir = dir
	a.libsErr = ""
	a.mu.Unlock()
	if err != nil {
		a.mu.Lock()
		a.libsErr = err.Error()
		a.mu.Unlock()
		a.emitStatus(err.Error())
		return
	}
	log.Printf("bootAI: DLL sẵn sàng tại %s", dir)

	mp := a.findModelFile()
	if mp == "" {
		log.Printf("bootAI: không tìm thấy file GGUF cạnh exe")
		a.emitStatus("Chưa tìm thấy file model .gguf cạnh file exe — hãy đặt Qwen3-4B-UD-Q3_K_XL.gguf cạnh VKSTrichxuatHS.exe rồi chọn lại model")
		return
	}
	log.Printf("bootAI: tự nạp model %s", mp)
	a.loadModelAsync(mp)
}

// findModelFile tìm model .gguf trong thư mục chứa exe (và thư mục chạy dev).
func (a *App) findModelFile() string {
	candidates := []string{"Qwen3-4B-UD-Q3_K_XL.gguf", "Qwen2.5-Coder-3B.gguf"}
	dirs := []string{}
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Dir(exe))
	}
	if wd, err := os.Getwd(); err == nil {
		dirs = append(dirs, wd)
	}
	for _, dir := range dirs {
		for _, name := range candidates {
			p := filepath.Join(dir, name)
			if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Size() > 1024*1024 {
				return p
			}
		}
	}
	// fallback: file .gguf bất kỳ cạnh exe
	for _, dir := range dirs {
		matches, _ := filepath.Glob(filepath.Join(dir, "*.gguf"))
		if len(matches) > 0 {
			return matches[0]
		}
	}
	return ""
}

func (a *App) loadModelAsync(path string) {
	a.mu.Lock()
	if a.loading {
		a.mu.Unlock()
		return
	}
	a.loading = true
	a.mu.Unlock()

	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("PANIC loadModel: %v\n%s", r, debug.Stack())
				a.mu.Lock()
				a.loadErr = "Lỗi nạp model: " + fmt.Sprint(r)
				a.mu.Unlock()
			}
			a.mu.Lock()
			a.loading = false
			a.mu.Unlock()
			a.emitStatus("")
		}()

		a.mu.Lock()
		a.modelPath = path
		a.mu.Unlock()
		a.emitStatus("Đang nạp model (lần đầu có thể mất vài giây)...")

		opts := ai.DefaultOptions(path)
		if err := a.engine.Load(a.libsDir, opts); err != nil {
			a.mu.Lock()
			a.loadErr = err.Error()
			a.mu.Unlock()
			return
		}
		a.mu.Lock()
		a.loadErr = ""
		a.mu.Unlock()
	}()
}

// emitStatus phát sự kiện "ai:status" kèm ghi chú.
func (a *App) emitStatus(msg string) {
	st := a.GetModelStatus()
	st.Message = msg
	if st.Message == "" {
		st.Message = a.loadErr
	}
	runtime.EventsEmit(a.ctx, "ai:status", st)
}

// toast phát thông báo tới giao diện.
func (a *App) toast(level, msg string) {
	runtime.EventsEmit(a.ctx, "toast", map[string]string{"level": level, "message": msg})
}

// ============================================================
// Bindings: trạng thái AI
// ============================================================

// GetAppInfo trả thông tin chung của ứng dụng.
func (a *App) GetAppInfo() map[string]string {
	return map[string]string{
		"version": AppVersion,
		"os":      "Windows 10/11 x64",
		"engine":  "llama.cpp (purego) + Qwen GGUF",
	}
}

// GetModelStatus trả trạng thái hiện tại của AI engine.
func (a *App) GetModelStatus() ModelStatus {
	a.mu.Lock()
	libsDir, libsErr := a.libsDir, a.libsErr
	loading, loadErr := a.loading, a.loadErr
	modelPath := a.modelPath
	a.mu.Unlock()

	loaded := a.engine.IsLoaded()
	_, nCtx, nThreads, gpu := 0, 0, 0, int32(0)
	if loaded {
		_, nCtx, nThreads, gpu = a.engine.Info()
	}
	found := false
	if modelPath == "" {
		modelPath = a.findModelFile()
	}
	if modelPath != "" {
		if st, err := os.Stat(modelPath); err == nil && !st.IsDir() {
			found = true
		}
	}
	return ModelStatus{
		LibsEmbedded: ai.LibsEmbedded(),
		LibsDir:      libsDir,
		LibsMessage:  libsErr,
		ModelPath:    modelPath,
		ModelFound:   found,
		Loaded:       loaded,
		Loading:      loading,
		Message:      loadErr,
		NCtx:         nCtx,
		NThreads:     nThreads,
		GpuLayers:    gpu,
		Version:      AppVersion,
	}
}

// SelectModelFile mở hộp thoại chọn file .gguf và bắt đầu nạp model.
func (a *App) SelectModelFile() (string, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Chọn file model GGUF",
		Filters: []runtime.FileFilter{
			{DisplayName: "Model GGUF (*.gguf)", Pattern: "*.gguf"},
		},
	})
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", nil
	}
	if a.libsDir == "" {
		return path, fmt.Errorf("thư viện llama.cpp chưa sẵn sàng: %s", a.libsErr)
	}
	a.loadModelAsync(path)
	return path, nil
}

// UnloadModel giải phóng model khỏi RAM.
func (a *App) UnloadModel() bool {
	_ = a.engine.Unload()
	a.emitStatus("")
	return true
}

// ============================================================
// Bindings Tab 1: PDF + trường dữ liệu + trích xuất
// ============================================================

// SelectPdfs mở hộp thoại chọn (nhiều) file PDF, đọc và phân tích từng file,
// phát sự kiện "select:progress" cho mỗi file xong.
func (a *App) SelectPdfs() ([]PdfMeta, error) {
	files, err := runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Chọn file PDF cần trích xuất",
		Filters: []runtime.FileFilter{
			{DisplayName: "Tài liệu PDF (*.pdf)", Pattern: "*.pdf"},
		},
	})
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return []PdfMeta{}, nil
	}

	out := make([]PdfMeta, 0, len(files))
	for i, f := range files {
		doc := pdf.ReadDocument(f)
		a.mu.Lock()
		a.docs[f] = doc
		a.mu.Unlock()
		out = append(out, PdfMeta{
			Path:      doc.Path,
			Name:      doc.Name,
			NumPages:  doc.NumPages,
			TextLen:   doc.TextLen,
			IsScanned: doc.IsScanned,
			Err:       doc.Err,
		})
		runtime.EventsEmit(a.ctx, "select:progress", map[string]any{"file": doc.Name, "index": i + 1, "total": len(files)})
	}
	return out, nil
}

// GetDocText trả văn bản đã trích của 1 file (giới hạn maxChars) để xem trước.
func (a *App) GetDocText(path string, maxChars int) string {
	doc := a.docFor(path)
	if doc == nil {
		return ""
	}
	txt := doc.Text
	if maxChars <= 0 {
		maxChars = 4000
	}
	if len([]rune(txt)) > maxChars {
		txt = string([]rune(txt)[:maxChars]) + "\n...[trích dẫn đến đây, file dài hơn]..."
	}
	return txt
}

// docFor lấy document đã cache hoặc đọc mới nếu chưa có.
func (a *App) docFor(path string) *pdf.Document {
	a.mu.Lock()
	doc := a.docs[path]
	a.mu.Unlock()
	if doc == nil {
		doc = pdf.ReadDocument(path)
		a.mu.Lock()
		a.docs[path] = doc
		a.mu.Unlock()
	}
	return doc
}

// AutoDetectSchema cho AI phân tích 1 file PDF mẫu và đề xuất bộ trường.
func (a *App) AutoDetectSchema(samplePath string) ([]extractor.Field, error) {
	if !a.engine.IsLoaded() {
		return nil, ai.ErrNotLoaded
	}
	doc := a.docFor(samplePath)
	if doc.IsScanned || strings.TrimSpace(doc.Text) == "" {
		return nil, fmt.Errorf("file mẫu không có lớp văn bản để phân tích (PDF ảnh scan?)")
	}

	user := a.engine.FitUserText(extractor.DetectSystemPrompt, extractor.BuildDetectUser(doc.Text), 4500)
	raw, err := a.engine.CompleteJSON(extractor.DetectSystemPrompt, user, 900)
	if err != nil {
		return nil, err
	}
	fields, err := extractor.ParseFields(raw)
	if err != nil {
		return nil, err
	}
	return fields, nil
}

// SaveSchemaTemplate lưu bộ trường hiện tại ra file JSON (mẫu cấu hình).
func (a *App) SaveSchemaTemplate(fields []extractor.Field) (string, error) {
	if len(fields) == 0 {
		return "", fmt.Errorf("danh sách trường trống")
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Lưu bộ mẫu cấu hình trường dữ liệu",
		DefaultFilename: "bo-truong-du-lieu.json",
		Filters: []runtime.FileFilter{
			{DisplayName: "Bộ mẫu cấu hình JSON (*.json)", Pattern: "*.json"},
		},
	})
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", nil
	}
	if !strings.HasSuffix(strings.ToLower(path), ".json") {
		path += ".json"
	}
	data, err := json.MarshalIndent(fields, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}
	a.toast("info", fmt.Sprintf("Đã lưu %d trường vào %s", len(fields), filepath.Base(path)))
	return path, nil
}

// LoadSchemaTemplate mở bộ mẫu cấu hình JSON đã lưu.
func (a *App) LoadSchemaTemplate() ([]extractor.Field, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Mở bộ mẫu cấu hình trường dữ liệu",
		Filters: []runtime.FileFilter{
			{DisplayName: "Bộ mẫu cấu hình JSON (*.json)", Pattern: "*.json"},
		},
	})
	if err != nil {
		return nil, err
	}
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var fields []extractor.Field
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil, fmt.Errorf("file JSON không đúng quy cách bộ trường: %w", err)
	}
	return fields, nil
}

// RunExtraction chạy lọc hàng loạt PDF theo bộ trường (bất đồng bộ).
// Phát sự kiện "extract:progress" mỗi file xong và "extract:done" khi hoàn tất.
func (a *App) RunExtraction(files []string, fields []extractor.Field, note string) bool {
	if len(files) == 0 || len(fields) == 0 {
		a.toast("error", "Hãy chọn file PDF và định nghĩa ít nhất 1 trường dữ liệu")
		return false
	}
	if !a.engine.IsLoaded() {
		a.toast("error", ai.ErrNotLoaded.Error())
		return false
	}
	a.mu.Lock()
	if a.extracting {
		a.mu.Unlock()
		a.toast("warn", "Đang có phiên trích xuất chạy — hãy chờ hoàn tất")
		return false
	}
	a.extracting = true
	a.mu.Unlock()

	go func() {
		defer func() {
			a.mu.Lock()
			a.extracting = false
			a.mu.Unlock()
		}()

		rows := make([]extractor.RowResult, 0, len(files))
		total := len(files)
		for i, f := range files {
			doc := a.docFor(f)
			rec := extractor.ExtractOne(doc.Name, doc.Text, fields, note, a.engine)
			rows = append(rows, rec)
			runtime.EventsEmit(a.ctx, "extract:progress", map[string]any{
				"file":   doc.Name,
				"index":  i + 1,
				"total":  total,
				"record": rec.Data,
				"err":    rec.Err,
			})
		}

		a.mu.Lock()
		a.lastRows = rows
		a.mu.Unlock()
		runtime.EventsEmit(a.ctx, "extract:done", map[string]any{"count": len(rows), "rows": rows})
	}()
	return true
}

// GetLastRows trả kết quả phiên trích xuất gần nhất.
func (a *App) GetLastRows() []extractor.RowResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lastRows
}

// ExportExcel xuất kết quả trích xuất ra file .xlsx (hộp thoại lưu).
func (a *App) ExportExcel(fields []extractor.Field, rows []extractor.RowResult) (string, error) {
	if len(rows) == 0 || len(fields) == 0 {
		return "", fmt.Errorf("chưa có dữ liệu để xuất")
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Xuất bảng kết quả trích xuất",
		DefaultFilename: fmt.Sprintf("ket-qua-trich-xuat-%s.xlsx", time.Now().Format("2006-01-02")),
		Filters: []runtime.FileFilter{
			{DisplayName: "Bảng tính Excel (*.xlsx)", Pattern: "*.xlsx"},
		},
	})
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", nil
	}
	if !strings.HasSuffix(strings.ToLower(path), ".xlsx") {
		path += ".xlsx"
	}

	headers := []string{"STT", "Tên file"}
	widths := []float64{6, 34}
	for _, f := range fields {
		headers = append(headers, f.Name)
		widths = append(widths, 26)
	}
	headers = append(headers, "Ghi chú")
	widths = append(widths, 36)

	var data [][]string
	for i, row := range rows {
		line := []string{fmt.Sprintf("%d", i+1), row.File}
		for _, f := range fields {
			line = append(line, row.Data[f.Key])
		}
		line = append(line, row.Err)
		data = append(data, line)
	}

	if err := report.WriteTable(path, "KetQua", headers, data, widths); err != nil {
		return "", err
	}
	a.toast("info", "Đã xuất file Excel: "+filepath.Base(path))
	return path, nil
}

// ============================================================
// Bindings Tab 2: mẫu .docx + AI soạn thảo
// ============================================================

// ImportDocxTemplate chọn file mẫu .docx và quét các biến {{...}}.
func (a *App) ImportDocxTemplate() (*TemplateInfo, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Chọn file mẫu .docx (Tờ trình / Quyết định / Báo cáo...)",
		Filters: []runtime.FileFilter{
			{DisplayName: "Mẫu Word (*.docx)", Pattern: "*.docx"},
		},
	})
	if err != nil {
		return nil, err
	}
	if path == "" {
		return nil, nil
	}
	vars, err := docgen.ScanTemplate(path)
	if err != nil {
		return nil, err
	}
	if len(vars) == 0 {
		return nil, fmt.Errorf("mẫu không chứa thẻ giữ chỗ {{ten_bien}} nào — hãy thêm các biến dạng {{can_cu_phap_ly}}, {{noi_dung_de_xuat}}... vào file Word")
	}
	return &TemplateInfo{Path: path, Name: filepath.Base(path), Vars: vars}, nil
}

// GenerateDocContent gọi AI viết nội dung cho từng biến của mẫu (bất đồng bộ).
// deleted là danh sách biến người dùng đã xóa (không cần) — AI bỏ qua các biến
// đó để tiết kiệm thời gian soạn thảo.
// Phát sự kiện "docgen:progress" sau mỗi biến và "docgen:done" khi xong.
func (a *App) GenerateDocContent(templatePath, dataJSON, note string, existing map[string]string, deleted []string) bool {
	if !a.engine.IsLoaded() {
		a.toast("error", ai.ErrNotLoaded.Error())
		return false
	}
	if templatePath == "" {
		a.toast("error", "Hãy import file mẫu .docx trước")
		return false
	}

	go func() {
		vars, err := docgen.ScanTemplate(templatePath)
		if err != nil {
			runtime.EventsEmit(a.ctx, "docgen:done", map[string]any{"err": err.Error()})
			return
		}
		if len(deleted) > 0 {
			del := make(map[string]bool, len(deleted))
			for _, k := range deleted {
				del[normalize.Key(k)] = true
			}
			kept := make([]docgen.VarInfo, 0, len(vars))
			for _, v := range vars {
				if !del[v.Name] {
					kept = append(kept, v)
				}
			}
			vars = kept
		}
		values, err := docgen.GenerateValues(a.engine, dataJSON, note, vars, existing, func(done, total int, name string) {
			runtime.EventsEmit(a.ctx, "docgen:progress", map[string]any{"done": done, "total": total, "name": name})
		})
		if err != nil {
			runtime.EventsEmit(a.ctx, "docgen:done", map[string]any{"err": err.Error()})
			return
		}
		runtime.EventsEmit(a.ctx, "docgen:done", map[string]any{"values": values})
	}()
	return true
}

// ExportDocx thay biến trong mẫu bằng giá trị đã xem trước và xuất file Word mới.
// deleted là danh sách biến người dùng đã xóa: biến được thay bằng chuỗi rỗng,
// đoạn trống chứa nó bị gỡ hẳn để văn bản xuất ra sạch sẽ.
func (a *App) ExportDocx(templatePath string, values map[string]string, deleted []string) (string, error) {
	if templatePath == "" {
		return "", fmt.Errorf("chưa chọn file mẫu .docx")
	}
	if len(values) == 0 && len(deleted) == 0 {
		return "", fmt.Errorf("chưa có nội dung để xuất")
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Xuất văn bản Word hoàn chỉnh",
		DefaultFilename: fmt.Sprintf("van-ban-soan-%s.docx", time.Now().Format("2006-01-02")),
		Filters: []runtime.FileFilter{
			{DisplayName: "Tài liệu Word (*.docx)", Pattern: "*.docx"},
		},
	})
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", nil
	}
	if !strings.HasSuffix(strings.ToLower(path), ".docx") {
		path += ".docx"
	}
	if err := docgen.RenderEx(templatePath, path, values, deleted); err != nil {
		return "", err
	}
	// Hậu kiểm sản phẩm (nguyên tắc "không bỏ sót im lặng"): quét lại file
	// vừa xuất, mọi biến còn sót đều được ghi log để truy vết qua app.log.
	if left, verr := docx.VerifyDocxOutput(path); verr != nil {
		log.Printf("verify: không hậu kiểm được %s: %v", filepath.Base(path), verr)
	} else if len(left) > 0 {
		log.Printf("verify: %s còn %d biến giữ chỗ: %s", filepath.Base(path), len(left), strings.Join(left, ", "))
	} else {
		log.Printf("verify: %s sạch — 0 biến sót", filepath.Base(path))
	}
	a.toast("info", "Đã xuất văn bản: "+filepath.Base(path))
	return path, nil
}

// VerifyDocxOutput quét file .docx (mẫu hoặc file đã xuất) và trả về danh sách
// biến giữ chỗ {{...}} còn sót — dùng cho bảng kiểm "Kiểm tra & Xuất bản"
// ở Bước 3 của giao diện: kết quả đo được, không cảm tính.
func (a *App) VerifyDocxOutput(path string) ([]string, error) {
	if path == "" {
		return nil, fmt.Errorf("chưa có đường dẫn file để kiểm tra")
	}
	return docx.VerifyDocxOutput(path)
}

// GetTemplatePreview phân tích cấu trúc trang của mẫu .docx (khối đoạn/bảng,
// canh lề, định dạng chữ, khổ giấy, lề trang) để giao diện vẽ khung xem trước
// dạng Word. Chỉ đọc file mẫu — không sửa gì.
func (a *App) GetTemplatePreview(templatePath string) (*docx.PreviewDoc, error) {
	if templatePath == "" {
		return nil, fmt.Errorf("chưa chọn file mẫu .docx")
	}
	return docgen.PreviewTemplate(templatePath)
}

// ============================================================
// Bindings Tab 3: Browser Agent
// ============================================================

// BrowserStart khởi chạy phiên tự động hoá trình duyệt (bất đồng bộ).
// Phát sự kiện "browser:step" mỗi bước và "browser:done" khi kết thúc.
func (a *App) BrowserStart(url, goal string) bool {
	if url == "" {
		a.toast("error", "Hãy nhập URL cần mở")
		return false
	}
	if goal == "" {
		a.toast("error", "Hãy nhập mục tiêu công việc")
		return false
	}
	if !a.engine.IsLoaded() {
		a.toast("error", ai.ErrNotLoaded.Error())
		return false
	}
	a.mu.Lock()
	if a.browserRunning {
		a.mu.Unlock()
		a.toast("warn", "Phiên tự động hoá đang chạy")
		return false
	}
	a.browserRunning = true
	a.mu.Unlock()

	go func() {
		defer func() {
			a.mu.Lock()
			a.browserRunning = false
			a.mu.Unlock()
			runtime.EventsEmit(a.ctx, "browser:done", map[string]any{"ok": true})
		}()

		onStep := func(st browser.Step) {
			runtime.EventsEmit(a.ctx, "browser:step", st)
		}
		if err := a.agent.Run(url, goal, a.engine, onStep); err != nil {
			runtime.EventsEmit(a.ctx, "browser:done", map[string]any{"ok": false, "err": err.Error()})
		}
	}()
	return true
}

// BrowserStop dừng phiên tự động hoá đang chạy.
func (a *App) BrowserStop() bool {
	a.agent.Stop()
	return true
}

// BrowserIsRunning báo phiên có đang chạy không.
func (a *App) BrowserIsRunning() bool {
	return a.agent.IsRunning()
}

// ============================================================
// Bindings OCR (v1.1.2) + Xuất Word sau OCR (v1.1.3): file PDF
// scan → viocr.exe → văn bản Word. Kế thừa kiến trúc viocr:
// engine OCR là 1 exe độc lập đặt cạnh VKSTrichxuatHS.exe; VKST
// trích ảnh trang (internal/pdfscan) rồi gọi viocr --json
// (internal/ocr). Chất lượng chấm bằng tỉ lệ âm tiết hợp lệ
// (internal/vi — ngưỡng 85% như pipeline của viocr).
// ============================================================

// configDir trả thư mục cấu hình ứng dụng (%AppData%\VKSTrichxuatHS) —
// cùng chỗ với app.log, chứa thêm viocr-path.txt.
func configDir() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "VKSTrichxuatHS")
}

// ViocrStatus báo trạng thái engine OCR: tự tìm viocr.exe cạnh exe VKST
// (hoặc theo đường dẫn người dùng đã chọn), kèm version tra bằng --version.
func (a *App) ViocrStatus() ViocrInfo {
	info := ocr.Locate(configDir())
	if info.Found && info.Version == "" {
		if v := ocr.Version(a.ctx, info.Path); v != "" {
			info.Version = strings.TrimSpace(strings.TrimPrefix(v, "viocr"))
		}
	}
	a.mu.Lock()
	a.viocr = info
	a.mu.Unlock()
	return info
}

// SelectViocrExe mở hộp thoại cho người dùng chỉ định viocr.exe khi không
// đặt cạnh VKSTrichxuatHS.exe. Đường dẫn được lưu lâu dài (viocr-path.txt).
func (a *App) SelectViocrExe() (ViocrInfo, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Chọn file engine OCR viocr (viocr.exe / viocr-windows-x64.exe)",
		Filters: []runtime.FileFilter{
			{DisplayName: "viocr engine", Pattern: "*.exe;viocr*"},
			{DisplayName: "Tất cả file", Pattern: "*"},
		},
	})
	if err != nil {
		return ViocrInfo{}, err
	}
	if path == "" {
		return a.ViocrStatus(), nil
	}
	if err := ocr.SavePath(configDir(), path); err != nil {
		return ViocrInfo{}, fmt.Errorf("không lưu được đường dẫn viocr: %w", err)
	}
	log.Printf("viocr: người dùng chỉ định engine: %s", path)
	return a.ViocrStatus(), nil
}

// ocrDocxPathFor — tên file Word xuất từ OCR: <thư mục PDF>/<tên>-ocr.docx.
func ocrDocxPathFor(pdfPath string) string {
	dir := filepath.Dir(pdfPath)
	base := strings.TrimSuffix(filepath.Base(pdfPath), filepath.Ext(pdfPath))
	return filepath.Join(dir, base+"-ocr.docx")
}

// OcrScanned OCR hàng loạt file PDF ảnh scan bằng viocr (bất đồng bộ, chạy
// tuần tự từng file). Quy trình mỗi file — mỗi bước đều đo được:
//   1) trích ảnh trang nhúng (internal/pdfscan, pure Go)
//   2) viocr.exe --json nhận dạng từng ảnh (internal/ocr, progress real-time);
//      exportWord=true → kèm cờ --docx: viocr tự viết <tên>-ocr.docx cạnh PDF
//   3) ghép văn bản + chấm chất lượng vi.ValidRatio (ngưỡng 85% của viocr)
//   4) thay document trong cache → Bước 1.3 AI nhận diện dùng như PDF thường
// Nội dung OCR giữ trong a.ocrPages để nút "📄 Word" xuất lại mà không OCR lần nữa.
// Phát sự kiện "ocr:progress" theo trang và "ocr:done" theo file.
func (a *App) OcrScanned(paths []string, exportWord bool) bool {
	if len(paths) == 0 {
		return false
	}
	a.mu.Lock()
	if a.ocrRunning {
		a.mu.Unlock()
		a.toast("warn", "Đang OCR file khác — hãy chờ hoàn tất")
		return false
	}
	a.ocrRunning = true
	vioc := a.viocr.Path
	a.mu.Unlock()
	if vioc == "" {
		info := ocr.Locate(configDir())
		if !info.Found {
			a.toast("error", "Chưa tìm thấy viocr.exe — đặt cạnh VKSTrichxuatHS.exe hoặc nhấn 'Chọn viocr.exe…'")
			a.mu.Lock()
			a.ocrRunning = false
			a.mu.Unlock()
			return false
		}
		vioc = info.Path
	}

	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("PANIC ocr: %v\n%s", r, debug.Stack())
			}
			a.mu.Lock()
			a.ocrRunning = false
			a.mu.Unlock()
		}()

		total := len(paths)
		for fi, p := range paths {
			start := time.Now()
			name := filepath.Base(p)
			docxPath := ""
			if exportWord {
				docxPath = ocrDocxPathFor(p)
			}
			emitDone := func(ok bool, pages int, ratio float64, textLen int, errStr string) {
				runtime.EventsEmit(a.ctx, "ocr:done", map[string]any{
					"file": name, "path": p, "ok": ok, "pages": pages,
					"ms": time.Since(start).Milliseconds(), "ratio": ratio,
					"textLen": textLen, "docx": docxPath, "err": errStr,
				})
			}

			tmp, err := os.MkdirTemp("", "vkst-ocr-*")
			if err != nil {
				emitDone(false, 0, 0, 0, "không tạo được thư mục tạm: "+err.Error())
				continue
			}
			// 1) Trích ảnh trang (progress: phase extract).
			imgs, err := pdfscan.ExtractPageImages(p, tmp, func(i, n int) {
				runtime.EventsEmit(a.ctx, "ocr:progress", map[string]any{
					"file": name, "page": i, "pages": n,
					"fileIndex": fi, "fileTotal": total, "phase": "extract",
				})
			})
			if err != nil {
				_ = os.RemoveAll(tmp)
				emitDone(false, 0, 0, 0, err.Error())
				continue
			}

			// 2) OCR từng ảnh (progress: phase ocr); exportWord → viocr --docx.
			pages, ocrErr := ocr.Run(a.ctx, vioc, imgs, docxPath, func(i, n int) {
				runtime.EventsEmit(a.ctx, "ocr:progress", map[string]any{
					"file": name, "page": i, "pages": n,
					"fileIndex": fi, "fileTotal": total, "phase": "ocr",
				})
			})
			if ocrErr != nil && len(pages) == 0 {
				_ = os.RemoveAll(tmp)
				emitDone(false, len(imgs), 0, 0, ocrErr.Error())
				continue
			}

			// 3) Ghép văn bản + chấm chất lượng âm tiết.
			text := ocr.JoinText(pages)
			ratio := vi.ValidRatio(text)
			doc := &pdf.Document{
				Path: p, Name: name, NumPages: len(imgs),
				Text: text, TextLen: utf8.RuneCountInString(text),
				IsScanned: false,
			}
			if ocrErr != nil {
				doc.Err = ocrErr.Error() // cảnh báo OCR một phần
			} else if ratio < vi.Threshold {
				doc.Err = fmt.Sprintf("chất lượng OCR thấp (%.0f%% < %.0f%%) — bản scan có thể mờ/nghiêng", ratio*100, vi.Threshold*100)
			}
			a.mu.Lock()
			a.docs[p] = doc
			a.ocrPages[p] = pages // giữ để nút 📄 Word xuất lại không cần OCR lại
			a.mu.Unlock()
			_ = os.RemoveAll(tmp)

			// Không báo file Word nếu viocr không ghi được (dir chỉ đọc...).
			if docxPath != "" {
				if _, serr := os.Stat(docxPath); serr != nil {
					log.Printf("ocr: không thấy file Word %s — %v", filepath.Base(docxPath), ocrErr)
					docxPath = ""
				}
			}

			// 4) Ghi log đo được (nguyên tắc: mọi bước đều có số liệu).
			log.Printf("ocr: %s — %d trang, %d ký tự, tỉ lệ âm tiết %.0f%%, %.1fs%s",
				name, len(imgs), doc.TextLen, ratio*100, time.Since(start).Seconds(),
				map[bool]string{true: ", Word: " + filepath.Base(docxPath), false: ""}[docxPath != ""])
			emitDone(true, len(imgs), ratio, doc.TextLen, "")
		}
	}()
	return true
}

// ExportOcrWord xuất file Word từ nội dung OCR ĐÃ CÓ trong phiên (không OCR
// lại): file <tên pdf>-ocr.docx cạnh file PDF, khổ A4 lề Nghị định 30/2020,
// Times New Roman 13pt, mỗi dòng OCR một đoạn, ngắt trang giữa các trang.
// Dùng cho nút "📄 Word" ở từng file sau khi OCR xong.
func (a *App) ExportOcrWord(path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("chưa có đường dẫn file PDF")
	}
	a.mu.Lock()
	pages := a.ocrPages[path]
	a.mu.Unlock()
	if len(pages) == 0 {
		return "", fmt.Errorf("chưa có nội dung OCR của file này trong phiên làm việc — hãy chạy OCR ở Bước 1.1 trước")
	}
	lines := make([][]string, len(pages))
	for i, pg := range pages {
		lines[i] = pg.Lines
	}
	out := ocrDocxPathFor(path)
	p, err := docx.WritePlainDocx(lines, out)
	if err != nil {
		return "", err
	}
	log.Printf("ocr-word: xuất %s từ nội dung OCR (%d trang)", filepath.Base(p), len(lines))
	a.toast("info", "Đã xuất Word từ nội dung OCR: "+filepath.Base(p))
	return p, nil
}

// OpenPath mở file/folder bằng ứng dụng mặc định của hệ điều hành
// (file .docx → Word/WPS, .xlsx → Excel...). Chỉ mở, không shell nào khác.
func (a *App) OpenPath(path string) error {
	if path == "" {
		return fmt.Errorf("đường dẫn rỗng")
	}
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("file không tồn tại: %s", path)
	}
	switch goruntime.GOOS {
	case "windows":
		return exec.Command("cmd", "/c", "start", "", path).Start()
	case "darwin":
		return exec.Command("open", path).Start()
	default:
		return exec.Command("xdg-open", path).Start()
	}
}
