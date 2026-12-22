# Hướng dẫn biên dịch VKSTrichxuatHS.exe trên Windows

Từng bước bằng lệnh **CMD / PowerShell**, từ máy trắng đến khi có file `VKSTrichxuatHS.exe` siêu nhẹ.

> Yêu cầu máy: Windows 10/11 64-bit, 8GB RAM trở lên. Không cần Visual Studio, không cần MinGW — toàn bộ toolchain là thuần Go (`CGO_ENABLED=0`).

---

## Bước 0 — Mở PowerShell

Nhấn `Win + X` → chọn **Terminal (PowerShell)**. Mọi lệnh dưới đây dán vào cửa sổ này.

## Bước 1 — Cài Go (≥ 1.26)

Cách 1 — winget (khuyên dùng):

```powershell
winget install GoLang.Go
```

Cách 2 — tải thủ công: vào <https://go.dev/dl/> tải file `go1.26.x.windows-amd64.msi`, chạy cài.

Kiểm tra (mở PowerShell **mới** sau khi cài):

```powershell
go version
# go version go1.26.0 windows/amd64  (hoặc mới hơn)
```

## Bước 2 — Cài Wails CLI và yzma CLI

```powershell
go install github.com/wailsapp/wails/v2/cmd/wails@latest
go install github.com/hybridgroup/yzma@latest
```

Kiểm tra (nếu báo "không nhận diện được lệnh" hãy mở PowerShell mới — `go\bin` cần có trong PATH):

```powershell
wails -version
yzma version
wails doctor
```

`wails doctor` phải hiện dòng `WebView2: installed` (Windows 10/11 đều có sẵn).

## Bước 3 — Tải mã nguồn dự án

```powershell
cd $env:USERPROFILE\Documents
git clone https://github.com/nguyenhuucuongTC21B/VKSTrichxuatHS
cd VKSTrichxuatHS
```

(Chưa có git thì cài: `winget install Git.Git`, hoặc tải ZIP từ GitHub và giải nén.)

## Bước 4 — Tải DLL llama.cpp qua yzma

Script `build.ps1` sẽ tự làm bước này. Nếu muốn làm thủ công:

```powershell
yzma install --lib llama_libs --processor cpu --os windows
```

- `--processor cpu` → bộ DLL CPU AVX2 (nhẹ nhất, chạy mọi máy, đúng mục tiêu ~25–35MB).
- `--processor vulkan` → bộ DLL Vulkan, máy nào có GPU rời (NVIDIA/AMD/Intel) sẽ **tự động offload** nhờ `NGpuLayers = 99`; file exe nặng hơn (~50–80MB).
- `--processor cuda` → bộ DLL CUDA lớn (~300MB) cho máy có NVIDIA + driver CUDA.

Sau lệnh trên, thư mục `llama_libs\` chứa `llama.dll`, `ggml.dll`, `ggml-base.dll`, `ggml-cpu.dll` (bản vulkan/cuda có thêm `ggml-vulkan.dll` hoặc `ggml-cuda.dll`...).

## Bước 5 — Nén DLL vào exe và biên dịch

Cách 1 — dùng script (khuyên dùng):

```powershell
.\build.ps1            # CPU AVX2
.\build.ps1 -Processor vulkan   # nếu muốn bản GPU
```

Script tự động: tải DLL qua yzma → `Compress-Archive` thành `internal\ai\libs.zip` (được `go:embed` nhúng vào exe) → `wails build -ldflags "-s -w" -clean`.

Cách 2 — thủ công:

```powershell
Compress-Archive -Path llama_libs\*.dll -DestinationPath internal\ai\libs.zip -Force
$env:CGO_ENABLED = "0"
wails build -ldflags "-s -w" -clean
```

Kết quả: `build\bin\VKSTrichxuatHS.exe` (kích thước hiển thị ở cuối script, mục tiêu 25–35MB bản CPU).

> Chú ý: `wails build` tự thêm `-tags desktop,production`. Build lần đầu sẽ mất vài phút để tải các module Go về cache.

## Bước 6 — Đặt file model cạnh exe

Tải model **Qwen3-4B-UD-Q3_K_XL.gguf (~2.1GB)**:

```powershell
cd build\bin
# Cách 1: yzma tự tải (nhờ repo Hugging Face, chỉ cần internet MỘT lần khi tải model)
yzma model get -u https://huggingface.co/unsloth/Qwen3-4B-GGUF/resolve/main/Qwen3-4B-UD-Q3_K_XL.gguf
# Cách 2: tải bằng trình duyệt hoặc aria2/curl rồi copy vào build\bin\
```

Cấu trúc thư mục cuối cùng:

```
build\bin\
├── VKSTrichxuatHS.exe
└── Qwen3-4B-UD-Q3_K_XL.gguf   ← đặt cạnh exe
```

## Bước 7 — Chạy

```powershell
.\build\bin\VKSTrichxuatHS.exe
```

- Lần khởi động đầu, DLL llama.cpp được giải nén vào `%LOCALAPPDATA%\VKSTrichxuatHS\libs\` (tự động, chỉ 1 lần).
- Model nạp bằng mmap → RAM tổng ~3–3.5GB khi AI đang làm việc.
- Nếu muốn đổi model: nhấn **"Chọn model…"** trên thanh trạng thái.

---

## Bảng lỗi thường gặp

| Hiện tượng | Nguyên nhân & cách xử lý |
|---|---|
| `wails` không chạy được | Mở PowerShell mới sau khi `go install`; kiểm tra `%USERPROFILE%\go\bin` có trong PATH |
| Build lỗi `embed libs.zip` | File `internal/ai/libs.zip` phải tồn tại (script tạo sẵn placeholder). Nếu lỡ xóa: tạo lại bằng lệnh Compress-Archive ở Bước 5 |
| Mở app báo "exe chưa được đóng gói DLL" | Bạn đang chạy exe build từ mã nguồn chưa có DLL — chạy lại `build.ps1` hoặc dùng exe của CI |
| Mở app báo "không tìm thấy file model" | Chưa đặt `.gguf` cạnh exe, hoặc đặt ở thư mục khác — nhấn "Chọn model…" |
| Trích xuất chậm | Máy 4 core thật là chậm với model 4B; dùng model `Qwen2.5-Coder-3B`/`Qwen3-1.7B` nhanh hơn, hoặc đóng gói bản vulkan |
| PDF báo "ẢNH SCAN" | PDF không có lớp văn bản — OCR trước bằng phần mềm OCR, sau đó trích xuất lại |
| Xuất Word lỗi "không mở được file" | File mẫu phải là `.docx` (không phải `.doc`); thẻ biến viết đúng `{{ten_bien}}` |
| Browser Agent báo không thấy trình duyệt | Cài Chrome, hoặc sửa lại Edge (Windows: `winget install Microsoft.Edge`) |

## Bản dựng từ GitHub (không cần máy có Go)

Repo có sẵn CI: vào **Actions → Build VKSTrichxuatHS.exe** chọn lần chạy mới nhất → tải artifact `VKSTrichxuatHS-exe`. Với tag `v*`, exe nằm sẵn trong **Releases**.
