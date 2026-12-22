# VKSTrichxuatHS

**Ứng dụng Windows Desktop thuần Go — trích xuất hồ sơ PDF và soạn thảo văn bản hành chính bằng AI chạy cục bộ 100% offline.**

> Một file `VKSTrichxuatHS.exe` duy nhất (~25–35MB) + file model `.gguf` đặt cạnh exe. Không cần Internet, không gửi dữ liệu ra ngoài, không cần cài trình biên dịch C/C++ (`CGO_ENABLED=0`).

## Tính năng

| Tab | Chức năng |
|---|---|
| **1 · Trích xuất PDF** | Chọn nhiều PDF → cảnh báo tự động PDF ảnh scan → **AI tự đề xuất bộ trường** (Auto-Detect Schema) → bảng thêm/sửa/xóa trường, **lưu/tải mẫu cấu hình JSON** → chạy lọc hàng loạt với tiến trình real-time → xuất `.xlsx` hoặc chuyển dữ liệu sang Tab 2 |
| **2 · Soạn thảo văn bản** | Import mẫu `.docx` (Tờ trình / Quyết định / Báo cáo) → **tự quét toàn bộ biến `{{ten_bien}}`** → AI viết nội dung hành chính chuẩn cho từng biến dựa trên dữ liệu PDF + ghi chú của bạn → xem trước & chỉnh sửa → **xuất file Word giữ nguyên 100% định dạng mẫu** (font, khung, bảng, thể thức Nghị định 30/2020/NĐ-CP) |
| **3 · Browser Agent** | Nhập URL + mục tiêu công việc → rút gọn DOM tiết kiệm token → AI sinh lệnh JSON (`click`, `input`, `extract`, `done`) → **go-rod điều khiển Chrome/Edge có sẵn trên máy** (không tải Chromium) |

## Kiến trúc

```
┌─────────────────────────── VKSTrichxuatHS.exe ───────────────────────────┐
│  Wails v2 GUI (Edge WebView2)  │  frontend: HTML/CSS/Vanilla JS (embed)  │
├───────────────────────────────────────────────────────────────────────────┤
│  app.go — Bindings (window.go.main.App.*)                                 │
│  ├─ internal/ai          llama.cpp qua purego (yzma) — ChatML, JSON/T     │
│  │    ├─ loader_windows.go: giải nén DLL nhúng → %LOCALAPPDATA%\libs      │
│  │    └─ engine.go: mmap, nCtx 4096, 4–6 threads, NGpuLayers=99           │
│  ├─ internal/pdf         ledongthuc/pdf — bóc tách + phát hiện scan       │
│  ├─ internal/extractor   Auto-Detect Schema + lọc hàng loạt               │
│  ├─ internal/docx        template engine {{...}} giữ nguyên định dạng     │
│  ├─ internal/docgen      AI soạn nội dung từng biến → render .docx        │
│  ├─ internal/browser     go-rod + DOM summarizer + JSON action loop       │
│  └─ internal/report      excelize — xuất .xlsx có định dạng               │
└───────────────────────────────────────────────────────────────────────────┘
        │                                   │
        ▼                                   ▼
  Qwen3-4B-UD-Q3_K_XL.gguf        %LOCALAPPDATA%\VKSTrichxuatHS\libs\
  (đặt CẠNH file exe, đọc mmap)   (llama.dll, ggml.dll... giải nén 1 lần)
```

## Thư viện chính (toàn bộ thuần Go, không CGO)

- GUI: [Wails v2](https://github.com/wailsapp/wails) (WebView2 có sẵn trên Windows)
- AI: [hybridgroup/yzma](https://github.com/hybridgroup/yzma) — binding llama.cpp bằng purego; DLL llama.cpp nhúng vào exe qua `go:embed`
- PDF: [ledongthuc/pdf](https://github.com/ledongthuc/pdf)
- Word: engine biến mẫu tự viết trên zip+XML stdlib (giữ nguyên từng byte phần không thay đổi)
- Excel: [xuri/excelize](https://github.com/xuri/excelize)
- Browser: [go-rod/rod](https://github.com/go-rod/rod) + `launcher.LookPath()` dùng Edge/Chrome của máy

## Chuẩn bị model

Tải **Qwen3-4B-UD-Q3_K_XL.gguf (~2.1GB)** và đặt **cùng thư mục với VKSTrichxuatHS.exe**:

```
https://huggingface.co/unsloth/Qwen3-4B-GGUF/resolve/main/Qwen3-4B-UD-Q3_K_XL.gguf
```

Hoặc bằng CLI yzma:

```powershell
yzma model get -u https://huggingface.co/unsloth/Qwen3-4B-GGUF/resolve/main/Qwen3-4B-UD-Q3_K_XL.gguf
```

Ứng dụng cũng tự nhận mọi file `*.gguf` khác cạnh exe (ví dụ `Qwen2.5-Coder-3B.gguf`).

## Build trên Windows

Xem hướng dẫn chi tiết từng bước: [docs/BUILD_WINDOWS.md](docs/BUILD_WINDOWS.md)

Tóm tắt (PowerShell):

```powershell
# Cài công cụ một lần
go install github.com/wailsapp/wails/v2/cmd/wails@latest
go install github.com/hybridgroup/yzma@latest

# Build (tự tải DLL llama.cpp qua yzma, nén nhúng vào exe, biên dịch)
git clone https://github.com/nguyenhuucuongTC21B/VKSTrichxuatHS
cd VKSTrichxuatHS
.\build.ps1

# Kết quả: build\bin\VKSTrichxuatHS.exe
```

## Deploy tự động bằng GitHub Actions

Repo này có sẵn workflow [`.github/workflows/build.yml`](.github/workflows/build.yml):

- **Mỗi lần push lên `main`**: GitHub tự build `VKSTrichxuatHS.exe` (CPU AVX2, `-ldflags "-s -w"`, CGO_ENABLED=0) và lưu vào **tab Actions → Artifacts**.
- **Khi tạo tag `v*`** (ví dụ `v1.0.0`): exe được đính kèm vào **Releases** — người dùng tải về, đặt file model cạnh exe là chạy ngay.

```powershell
git tag v1.0.0
git push origin v1.0.0
```

## Tối ưu cho máy 8GB RAM (không GPU rời)

| Tham số | Giá trị | Lý do |
|---|---|---|
| `UseMmap` / `LoadMode` | mmap | Model 2.1GB đọc trực tiếp từ ổ đĩa, không chiếm RAM đầy đủ |
| `NCtx` | 4096 | Đủ ngữ cảnh để tổng hợp hồ sơ viết báo cáo/tờ trình |
| `NThreads` | 4–6 | Windows còn luồng rảnh để giao diện mượt |
| `NGpuLayers` | 99 | Tự offload GPU **nếu** đóng gói backend Vulkan/CUDA; không có GPU thì chạy CPU AVX2 |
| RAM tổng khi chạy | ~3–3.5GB | Model (mmap, phần nóng) + KV cache + buffer tính toán |
| Temperature | 0.1 (JSON) / 0.3 (văn bản) | JSON ổn định — văn bản tự nhiên mà bám sát sự thật |

## Cấu trúc dự án

```
VKSTrichxuatHS/
├── main.go                      # Wails entry, embed frontend/
├── app.go                       # Bindings cho 3 tab
├── wails.json
├── go.mod
├── build.ps1                    # Build script (tải DLL qua yzma → libs.zip → wails build)
├── build/                       # Icon, manifest, info.json cho exe
├── .github/workflows/build.yml  # CI tự build exe + release
├── internal/
│   ├── ai/                      # engine + loader DLL (libs.zip / libs/)
│   ├── pdf/reader.go
│   ├── extractor/service.go
│   ├── docx/template.go         # máy biến mẫu {{...}} giữ nguyên định dạng
│   ├── docgen/generator.go
│   ├── browser/agent.go
│   ├── report/excel.go
│   └── normalize/normalize.go
├── frontend/                    # index.html, style.css, app.js (không cần npm)
├── samples/                     # mẫu .docx + mẫu cấu hình JSON
└── docs/BUILD_WINDOWS.md
```

## Lưu ý quan trọng

- **PDF ảnh scan**: thư viện đọc PDF thuần Go chỉ bóc tách được lớp văn bản. File scan sẽ bị cảnh báo (badge đỏ) — hãy OCR bằng phần mềm khác trước.
- **Mẫu .docx**: phải lưu ở định dạng `.docx` hiện đại (không phải `.doc` cũ). Biến giữ chỗ dạng `{{ten_bien}}` — xem mẫu ví dụ tại `samples/`.
- **Browser Agent** yêu cầu máy có Chrome hoặc Edge (Windows 10/11 mặc định có Edge). Agent chạy có cửa sổ trình duyệt để bạn quan sát, có nút Dừng khẩn cấp.
- **Offline tuyệt đối**: không có lời gọi mạng nào lúc runtime. DLL trích xuất vào `%LOCALAPPDATA%` và model đọc từ ổ đĩa cục bộ.
- **Nhật ký lỗi**: app ghi log khởi động và lỗi AI vào `%APPDATA%\VKSTrichxuatHS\app.log` (`C:\Users\<tên bạn>\AppData\Roaming\VKSTrichxuatHS\app.log`). Nếu exe không mở được cửa sổ hoặc AI báo lỗi, mở file này để xem nguyên nhân — mỗi lần chạy đều ghi thêm vào cuối.
- **DLL chỉ giữ phần cần thiết**: exe nhúng `llama.dll`, `ggml.dll`, `ggml-base.dll`, `libomp.dll`, `ggml-rpc.dll` và `ggml-cpu-*.dll` (dispatch theo CPU). Các DLL tool (`llama-common.dll`, `mtmd.dll`, `*-impl.dll`) bị loại — app chỉ dùng binding yzma, không dùng llama-cli/server.

