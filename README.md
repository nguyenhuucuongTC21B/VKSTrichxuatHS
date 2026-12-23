# VKSTrichxuatHS

**Ứng dụng Windows Desktop thuần Go — trích xuất hồ sơ PDF và soạn thảo văn bản hành chính bằng AI chạy cục bộ 100% offline.**

> Một file `VKSTrichxuatHS.exe` duy nhất (~25–35MB) + file model `.gguf` và `viocr.exe` (OCR file scan, tuỳ chọn) đặt cạnh exe. Không cần Internet, không gửi dữ liệu ra ngoài, không cần cài trình biên dịch C/C++ (`CGO_ENABLED=0`).

## Tính năng

Giao diện tổ chức theo **quy trình 4 bước có tiêu chí nghiệm thu** (ribbon trạng thái hiển thị vị trí và điều kiện đạt của từng bước ngay dưới thanh tab):

| Bước | Chức năng |
|---|---|
| **1 · Nguồn dữ liệu (PDF → Excel)** | Chọn nhiều PDF → cảnh báo tự động PDF ảnh scan → **OCR file scan bằng viocr** (kèm chấm chất lượng âm tiết ≥ 85% và **xuất Word từ nội dung OCR**) → **AI tự đề xuất bộ trường trên 2 nhánh nguồn** (PDF có lớp văn bản hoặc PDF đã OCR) → bảng thêm/sửa/xóa trường, **lưu/tải mẫu cấu hình JSON** → chạy lọc hàng loạt với tiến trình real-time → xuất `.xlsx` hoặc gửi dữ liệu sang Bước 2 |
| **2 · Mẫu & Soạn nội dung** | Import mẫu `.docx` (Tờ trình / Quyết định / Báo cáo) → **tự quét toàn bộ biến `{{ten_bien}}`** → AI viết nội dung hành chính chuẩn cho từng biến dựa trên dữ liệu PDF + ghi chú của bạn → chỉnh sửa trực tiếp từng biến |
| **3 · Kiểm tra & Xuất bản** | **Bảng kiểm trước khi xuất** (nguồn dữ liệu / mẫu / nội dung biến / AI engine — mỗi tiêu chí có bằng chứng đo được) → **xem trước trang giấy A4** đúng định dạng mẫu → xuất file Word giữ nguyên 100% định dạng (font, khung, bảng, thể thức Nghị định 30/2020/NĐ-CP) → **hậu kiểm tự động: quét lại file xuất ra, báo số biến còn sót** |
| **4 · Browser Agent** (công cụ phụ) | Nhập URL + mục tiêu công việc → rút gọn DOM tiết kiệm token → AI sinh lệnh JSON (`click`, `input`, `extract`, `done`) → **go-rod điều khiển Chrome/Edge có sẵn trên máy** (không tải Chromium) |

### Xóa biến không cần & Xem trước Word (Bước 2–3)

- **Nút ✕ bên cạnh từng biến** AI phát hiện: biến nào không cần cho văn bản cuối thì xóa đi — biến đã xóa được thay bằng chuỗi rỗng khi xuất và **đoạn văn trống chứa nó bị gỡ bỏ hẳn** (an toàn cho đoạn nằm trong bảng, chứa ảnh). AI cũng **bỏ qua biến đã xóa** khi soạn thảo nên chạy nhanh hơn đáng kể. Xóa nhầm? Nhấn ↩ trên chip hoặc "khôi phục tất cả".
- **Khung "Xem trước Word"** (Bước 3.2): trang giấy A4 (đúng khổ và lề trang của mẫu, canh lề/đậm/nghiêng/cỡ chữ theo run của mẫu, vẽ bảng biểu) hiển thị trực quan văn bản sau khi thay biến — cập nhật **ngay khi bạn gõ** ở Bước 2.3. Giá trị đã điền **nền vàng**, thẻ chưa có nội dung **{{đỏ}}**, biến đã xóa không hiển thị.

## Mới ở bản 1.1.3 — Xuất Word sau OCR + AI nhận diện 2 nhánh nguồn

- **Xuất Word sau khi OCR (Bước 1.1):** tích chọn "📄 Xuất Word sau OCR" (mặc định bật) — ngay sau khi OCR xong, engine viocr tự viết file `<tên pdf>-ocr.docx` chứa toàn bộ nội dung nhận dạng ra cạnh file PDF (cờ `--docx`, tính năng "OCR ảnh → Word" của viocr v3.0: đoạn theo dòng đọc, ngắt trang giữa các trang, hiệu chỉnh âm tiết có kiểm soát).
- **Xuất lại Word bất cứ lúc nào trong phiên:** nút **📄 Word** ở từng file đã OCR — dựng file Word từ nội dung OCR đã giữ trong bộ nhớ (không OCR lần nữa) bằng bộ viết thuần Go `internal/docx/ocrdocx.go`: khổ A4, lề Nghị định 30/2020/NĐ-CP (trái 3cm, phải 1,5cm, trên/dưới 2,5cm), Times New Roman 13pt; file ra được chính bộ hậu kiểm của VKST (`VerifySanity` + `VerifyDocxOutput`) kiểm tra trong test.
- **AI nhận diện trên 2 nhánh nguồn (Bước 1.2):** dropdown chọn file mẫu mới — **① PDF có lớp văn bản** (trích chữ trực tiếp, như cũ) hoặc **② PDF scan đã OCR** (AI dùng nội dung nhận dạng của viocr, file mẫu có nhãn "nguồn OCR ✓ kèm tỉ lệ âm tiết"). Cả 2 nhánh hội tụ về cùng một luồng: bộ trường → chạy lọc hàng loạt → Excel/Bước 2; log ghi rõ mỗi đề xuất sinh từ nguồn nào.

## Mới ở bản 1.1.2 — OCR file scan tích hợp (kế thừa engine viocr)

File PDF **ảnh scan** giờ dùng được trọn vẹn trong quy trình: VKST trích ảnh từng trang nhúng trong PDF rồi đưa cho **viocr** — engine OCR tiếng Việt offline (PP-OCRv5 det + VietOCR rec, cùng tác giả, đặt cạnh `VKSTrichxuatHS.exe`) — nhận dạng xong tự động vào lại Bước 1.3 như PDF thường.

- **Kiến trúc bridge, không phá tính thuần Go**: VKST giữ nguyên `CGO_ENABLED=0` — phần nặng (model ~290MB + ONNX Runtime) nằm trong `viocr.exe` độc lập. Giao tiếp qua CLI: `viocr --json --quiet trang1.jpg trang2.png…` → mỗi trang 1 dòng JSON trên stdout (`internal/ocr`), tiến trình real-time theo từng trang.
- **Trích ảnh trang thuần Go** (`internal/pdfscan`): giải mã ảnh nhúng DCTDecode (JPEG máy scan), FlateDecode thô (Gray/RGB 8-bit và bitmap 1-bit), chuỗi filter kép `[/FlateDecode /DCTDecode]`; tự loại mộc/con dấu (< 400px); JPX/CCITTFax/JBIG2 được nhận diện và báo rõ là chưa hỗ trợ thay vì im lặng.
- **Cổng chất lượng OCR** (`internal/vi` — port từ bộ hiệu chỉnh có kiểm soát M4 của viocr): chấm tỉ lệ âm tiết tiếng Việt hợp lệ trên từ điển **18.778 âm tiết** nhúng sẵn; **≥ 85% đạt** (đúng ngưỡng phân loại trang của viocr) — dưới ngưỡng sẽ cảnh báo để người dùng scan lại, không chấp nhận im lặng. Chuẩn hoá NFC/NFD đầy đủ (khắc phục lỗi tách token khi OCR trả về dạng decomposed).
- **Đo được mọi bước**: thời gian trích ảnh, thời gian OCR trung bình/trang, số ký tự sau OCR, tỉ lệ âm tiết — hiển thị tại Bước 1.1, badge file chuyển thành `OCR ✓ 97%`, đồng thời ghi vào app.log.
- **Cấu hình zero-touch**: tự tìm `viocr.exe` cạnh exe VKST (các tên `viocr.exe`, `viocr-windows-x64.exe`…), không thấy thì nhấn "Chọn viocr.exe…" — đường dẫn lưu lâu dài tại `%AppData%\VKSTrichxuatHS\viocr-path.txt`.
- **Công cụ chẩn đoán**: `go run ./tools/e2eocr <file.pdf> [viocr] [ra.docx]` chạy toàn chuỗi không cần GUI (trích ảnh → OCR → chấm chất lượng → kiểm file Word) — dùng để kiểm chứng máy thật.
- **Giới hạn đã công bố**: chỉ OCR PDF scan dạng ảnh trang JPEG/Flate (chiếm gần hết máy scan phổ thông); JPX (JPEG2000)/CCITT/JBIG2 chưa hỗ trợ; thứ tự trang = thứ tự object ảnh trong file (đúng quy ước máy scan 1 ảnh/trang).

## Mới ở bản 1.1.0 — quy trình làm việc khoa học (kế thừa từ dự án viocr)

Các ưu điểm đã được nghiên cứu từ mã nguồn `viocr` và chuyển hóa phù hợp với mô hình desktop Wails — mỗi điểm đều có lý do kỹ thuật, không chép máy móc:

| Nguyên tắc ở viocr | Áp dụng vào VKSTrichxuatHS |
|---|---|
| Các panel đánh số `1. ĐẦU VÀO → 2. KẾT QUẢ` + phân loại trang có ngưỡng nghiệm thu (tỉ lệ âm tiết ≥ 85%) | **Ribbon quy trình 4 bước** dưới thanh tab: mỗi bước hiện trạng thái (đạt / cảnh báo / chưa làm) kèm số liệu cụ thể; nhấn vào bước để chuyển tab |
| Bộ hiệu chỉnh **CÓ KIỂM SOÁT** — "mọi chỗ sửa đều ghi log, không sửa im lặng" (M4), modal "Chỗ đã sửa" | **Nhật ký phiên làm việc**: mọi thao tác (import mẫu, xóa/khôi phục biến, AI soạn, OCR, xuất file…) được ghi kèm thời gian, xem lại qua nút 🕘 trên thanh tab (tối đa 200 dòng); đồng bộ ghi vào `app.log` |
| **Bench M6** — CER/WER đo bằng số, "không cảm tính"; UI hiển thị ký tự/độ tin cậy/thời gian | **Dòng thống kê đo được** sau mỗi thao tác: số file lỗi + thời gian trích xuất; số biến AI đã soạn + thời gian trung bình/biến |
| Hậu kiểm sản phẩm (pNeedsRebuild so CER > 20% mới dựng lại; bench gold/out) | **Hậu kiểm tự động sau xuất**: `internal/docx/verify.go` quét lại file `.docx` vừa tạo (cùng quy ước ghép text theo đoạn với engine thay thế), liệt kê biến còn sót; unit test bảo trợ; nút "Quét lại file đã xuất" |
| Trang chữ PDF chưa đạt ngưỡng → chặn đưa vào đường Text | **Bảng kiểm preflight Bước 3.1**: 4 tiêu chí (nguồn / mẫu / nội dung / AI) với màu trạng thái; nút Xuất tự khóa khi chưa có mẫu; biến thiếu nội dung phải được xác nhận "vẫn xuất bản nháp" mới cho qua |
| Modal **Hướng dẫn / Giới thiệu** ngay trong giao diện | **Modal Hướng dẫn** (F1): quy trình 4 bước, nguyên tắc làm việc, phím tắt (`Ctrl+1..4` chuyển bước, `Esc` đóng) |

Không chuyển sang: giao diện web local (VKST là desktop Wails có sẵn); layout sidebar (ribbon đạt cùng mục tiêu định vị quy trình mà không phá bố cục hiện có).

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
│  ├─ internal/pdfscan     trích ảnh trang scan (DCT/Flate) cho đường OCR   │
│  ├─ internal/ocr         bridge gọi viocr.exe --json [--docx]             │
│  ├─ internal/vi          cổng chất lượng: từ điển 18.778 âm tiết ≥ 85%    │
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
├── app.go                       # Bindings cho 4 bước quy trình + OCR
├── wails.json
├── go.mod
├── build.ps1                    # Build script (tải DLL qua yzma → libs.zip → wails build)
├── build/                       # Icon, manifest, info.json cho exe
├── .github/workflows/build.yml  # CI tự build exe + release
├── internal/
│   ├── ai/                      # engine + loader DLL (libs.zip / libs/)
│   ├── pdf/reader.go
│   ├── pdfscan/pdfscan.go       # trích ảnh trang scan (DCT/Flate) thuần Go
│   ├── ocr/ocr.go               # bridge gọi viocr.exe --json [--docx]
│   ├── vi/vi.go                 # cổng chất lượng âm tiết (từ điển nhúng)
│   ├── extractor/service.go
│   ├── docx/template.go         # máy biến mẫu {{...}} giữ nguyên định dạng
│   ├── docx/verify.go           # hậu kiểm: quét biến còn sót sau xuất
│   ├── docx/ocrdocx.go          # viết Word từ nội dung OCR (A4, ND30/2020)
│   ├── docgen/generator.go
│   ├── browser/agent.go
│   ├── report/excel.go
│   └── normalize/normalize.go
├── frontend/                    # index.html, style.css, app.js (không cần npm)
├── tools/e2eocr/                # chẩn đoán đường OCR không cần GUI
├── samples/                     # mẫu .docx + mẫu cấu hình JSON
└── docs/BUILD_WINDOWS.md
```

## Lưu ý quan trọng

- **PDF ảnh scan (bản 1.1.2+)**: được OCR trực tiếp trong phần mềm qua engine **viocr** — chỉ cần đặt `viocr.exe` (tải từ github.com/nguyenhuucuongTC21B/viocr, bản 64-bit Windows ~290MB chứa sẵn model) cạnh `VKSTrichxuatHS.exe`. Tích "📄 Xuất Word sau OCR" để nhận thêm file `ten-file-ocr.docx`; không có viocr thì vẫn cảnh báo badge đỏ như cũ.
- **Mẫu .docx**: phải lưu ở định dạng `.docx` hiện đại (không phải `.doc` cũ). Biến giữ chỗ dạng `{{ten_bien}}` — xem mẫu ví dụ tại `samples/`.
- **Browser Agent** yêu cầu máy có Chrome hoặc Edge (Windows 10/11 mặc định có Edge). Agent chạy có cửa sổ trình duyệt để bạn quan sát, có nút Dừng khẩn cấp.
- **Offline tuyệt đối**: không có lời gọi mạng nào lúc runtime. DLL trích xuất vào `%LOCALAPPDATA%` và model đọc từ ổ đĩa cục bộ.
- **Nhật ký lỗi**: app ghi log khởi động và lỗi AI vào `%APPDATA%\VKSTrichxuatHS\app.log` (`C:\Users\<tên bạn>\AppData\Roaming\VKSTrichxuatHS\app.log`). Nếu exe không mở được cửa sổ hoặc AI báo lỗi, mở file này để xem nguyên nhân — mỗi lần chạy đều ghi thêm vào cuối.
- **DLL chỉ giữ phần cần thiết**: exe nhúng `llama.dll`, `ggml.dll`, `ggml-base.dll`, `libomp.dll`, `ggml-rpc.dll` và `ggml-cpu-*.dll` (dispatch theo CPU). Các DLL tool (`llama-common.dll`, `mtmd.dll`, `*-impl.dll`) bị loại — app chỉ dùng binding yzma, không dùng llama-cli/server.

