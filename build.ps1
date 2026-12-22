# ============================================================
#  build.ps1 — Đóng gói VKSTrichxuatHS.exe siêu nhẹ (thuần Go, CGO_ENABLED=0)
#  Cách dùng (PowerShell trên Windows):
#     .\build.ps1                     # CPU AVX2 (nhẹ nhất, chạy mọi máy)
#     .\build.ps1 -Processor vulkan   # tự dùng GPU nếu máy có (rủi ro lớn hơn DLL)
#  Yêu cầu đã cài: Go >= 1.26, Wails CLI, yzma CLI (xem docs\BUILD_WINDOWS.md)
# ============================================================
param(
    [ValidateSet("cpu", "vulkan")]
    [string]$Processor = "cpu"
)

$ErrorActionPreference = "Stop"
Push-Location $PSScriptRoot
try {
    Write-Host "== [1/5] Kiểm tra công cụ ==" -ForegroundColor Cyan
    foreach ($tool in @("go", "wails", "yzma")) {
        if (-not (Get-Command $tool -ErrorAction SilentlyContinue)) {
            throw "Chưa cài '$tool'. Xem docs\BUILD_WINDOWS.md để cài."
        }
    }
    go version

    Write-Host "== [2/5] Tải DLL llama.cpp qua yzma (processor: $Processor) ==" -ForegroundColor Cyan
    if (Test-Path ".\llama_libs") { Remove-Item ".\llama_libs" -Recurse -Force }
    yzma install --lib llama_libs --processor $Processor --os windows

    $dlls = Get-ChildItem ".\llama_libs" -Filter "*.dll" -ErrorAction SilentlyContinue
    if (-not $dlls -or $dlls.Count -eq 0) { throw "yzma không tải được DLL nào vào llama_libs\" }
    Write-Host ("   Đã tải {0} DLL: {1} MB" -f $dlls.Count, [math]::Round((($dlls | Measure-Object Length -Sum).Sum / 1MB), 1)) -ForegroundColor Green

    Write-Host "== [3/5] Nén DLL vào internal/ai/libs.zip để nhúng vào exe ==" -ForegroundColor Cyan
    if (Test-Path ".\internal\ai\libs.zip") { Remove-Item ".\internal\ai\libs.zip" -Force }
    # Chỉ giữ DLL app cần: llama.dll, ggml.dll, ggml-base.dll, libomp.dll,
    # ggml-rpc.dll, ggml-cpu-*.dll — bỏ llama-common.dll/mtmd.dll/*-impl.dll
    # (chỉ dành cho tool llama-cli/server) để exe nhẹ đi ~10MB.
    $keep = @('llama.dll','ggml.dll','ggml-base.dll','libomp.dll','ggml-rpc.dll')
    $keep += (Get-ChildItem ".\llama_libs" -Filter 'ggml-cpu-*.dll' | Select-Object -ExpandProperty Name)
    $paths = $keep | ForEach-Object { ".\llama_libs\$_" }
    Compress-Archive -Path $paths -DestinationPath ".\internal\ai\libs.zip" -CompressionLevel Optimal -Force
    Write-Host ("   libs.zip: {0} MB ({1} DLL)" -f [math]::Round((Get-Item ".\internal\ai\libs.zip").Length / 1MB, 1), $keep.Count) -ForegroundColor Green

    Write-Host "== [4/5] Biên dịch wails build (CGO_ENABLED=0, -ldflags `"-s -w`") ==" -ForegroundColor Cyan
    $env:CGO_ENABLED = "0"
    wails build -ldflags "-s -w" -clean

    Write-Host "== [5/5] Hoàn tất ==" -ForegroundColor Cyan
    $exe = ".\build\bin\VKSTrichxuatHS.exe"
    if (-not (Test-Path $exe)) { throw "Không tìm thấy $exe sau khi build" }
    $size = [math]::Round((Get-Item $exe).Length / 1MB, 1)
    Write-Host ("   File: {0}  ({1} MB)" -f (Resolve-Path $exe).Path, $size) -ForegroundColor Green
    Write-Host ""
    Write-Host "Bước tiếp theo:" -ForegroundColor Yellow
    Write-Host "  1. Tải model: đặt Qwen3-4B-UD-Q3_K_XL.gguf CẠNH file VKSTrichxuatHS.exe" -ForegroundColor Yellow
    Write-Host "     (https://huggingface.co/unsloth/Qwen3-4B-GGUF/resolve/main/Qwen3-4B-UD-Q3_K_XL.gguf)"
    Write-Host "     hoặc:  yzma model get -u https://huggingface.co/unsloth/Qwen3-4B-GGUF/resolve/main/Qwen3-4B-UD-Q3_K_XL.gguf"
    Write-Host "  2. Chạy build\bin\VKSTrichxuatHS.exe"
}
finally {
    Pop-Location
}
