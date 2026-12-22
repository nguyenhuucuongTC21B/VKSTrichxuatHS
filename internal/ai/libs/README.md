# Thư mục nhúng DLL llama.cpp (cách đóng gói "trần")

Ngoài cách chính thức (libs.zip do `build.ps1` tạo), bạn có thể copy trực tiếp các
DLL của llama.cpp vào thư mục này; loader sẽ nhúng tất cả vào exe khi biên dịch:

- Bắt buộc: `llama.dll`, `ggml.dll`, `ggml-base.dll`, `ggml-cpu.dll`
- Tùy chọn (GPU): `ggml-vulkan.dll` + các file phụ trợ đi kèm trong bộ tải về

Cách lấy DLL chuẩn (khuyên dùng): chạy `build.ps1` — script sẽ gọi
`yzma install --lib llama_libs --processor cpu --os windows` rồi tự đóng gói.

Chú ý: file README.md này bị loader bỏ qua (chỉ trích *.dll/*.so/*.dylib).
