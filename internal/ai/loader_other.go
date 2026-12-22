//go:build !windows

package ai

import (
	"errors"
	"os"
	"path/filepath"
)

// Trên Linux/macOS (chỉ dùng khi phát triển, không phải mục tiêu đóng gói),
// trỏ YZMA_LIB tới thư mục chứa libllama.so/libllama.dylib.

// AppDirName khớp với Windows để code chung dùng được.
const AppDirName = "VKSTrichxuatHS"

// LibsDir trả về đường dẫn thư viện cho hệ không phải Windows.
func LibsDir() string {
	return filepath.Join(os.TempDir(), AppDirName, "libs")
}

// LibsEmbedded luôn false trên nền không phải Windows.
func LibsEmbedded() bool { return false }

// EnsureLibraries trả về thư mục thư viện từ biến môi trường YZMA_LIB.
func EnsureLibraries() (string, error) {
	if p := os.Getenv("YZMA_LIB"); p != "" {
		return p, nil
	}
	return "", errors.New("chưa đặt YZMA_LIB (đường dẫn chứa libllama.so/libllama.dylib)")
}
