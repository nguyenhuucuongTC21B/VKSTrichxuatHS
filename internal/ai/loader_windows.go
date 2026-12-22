//go:build windows

package ai

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// DLL của llama.cpp được nhúng trực tiếp vào exe dưới dạng libs.zip
// (nén zip để giảm kích thước file exe; giải nén một lần khi khởi động).
// build.ps1 / GitHub Actions sẽ tạo libs.zip từ llama.cpp DLL tải về bằng lệnh
// `yzma install` trước khi biên dịch. Nếu libs.zip rỗng (chưa đóng gói DLL),
// exe vẫn build được nhưng sẽ báo lỗi rõ ràng khi chạy.
//
//go:embed libs.zip
var libsZip []byte

// Hỗ trợ thêm cách nhúng DLL "trần": copy trực tiếp *.dll vào internal/ai/libs/.
//
//go:embed all:libs
var libsFS embed.FS

// AppDirName là tên thư mục dữ liệu trong %LOCALAPPDATA%.
const AppDirName = "VKSTrichxuatHS"

// LibsDir trả về thư mục đích giải nén: %LOCALAPPDATA%\VKSTrichxuatHS\libs
func LibsDir() string {
	return filepath.Join(os.Getenv("LOCALAPPDATA"), AppDirName, "libs")
}

// LibsEmbedded báo đã có DLL được đóng gói vào exe hay chưa.
func LibsEmbedded() bool {
	return countEmbeddedLibs() > 0
}

func countEmbeddedLibs() int {
	n := 0
	if len(libsZip) > 100 {
		if zr, err := zip.NewReader(bytes.NewReader(libsZip), int64(len(libsZip))); err == nil {
			for _, f := range zr.File {
				if isLibFile(f.Name) {
					n++
				}
			}
		}
	}
	_ = fs.WalkDir(libsFS, "libs", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && isLibFile(p) {
			n++
		}
		return nil
	})
	return n
}

// isLibFile chỉ lấy file thư viện động, bỏ qua README v.v.
func isLibFile(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".dll" || ext == ".so" || ext == ".dylib" || ext == ".metal"
}

// fingerprint là mã băm của toàn bộ payload DLL nhúng; dùng để biết khi nào
// cần giải nén lại (ví dụ sau khi nâng cấp exe có DLL llama.cpp mới).
func fingerprint() string {
	h := sha256.New()
	h.Write(libsZip)
	_ = fs.WalkDir(libsFS, "libs", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !isLibFile(p) {
			return nil
		}
		if data, e2 := libsFS.ReadFile(p); e2 == nil {
			h.Write([]byte(p))
			h.Write(data)
		}
		return nil
	})
	return hex.EncodeToString(h.Sum(nil))
}

// EnsureLibraries giải nén DLL llama.cpp nhúng trong exe ra
// %LOCALAPPDATA%\VKSTrichxuatHS\libs (chỉ chạy đúng 1 lần khi thay đổi payload)
// và trả về đường dẫn thư mục đó để llama.Load() sử dụng.
func EnsureLibraries() (string, error) {
	dest := LibsDir()
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return "", fmt.Errorf("không tạo được thư mục %s: %w", dest, err)
	}

	want := fingerprint()
	if haveEmbeddedLibs(dest, want) {
		return dest, nil
	}

	n := 0
	// 1) Giải nén từ libs.zip (cách đóng gói chính thức).
	if len(libsZip) > 100 {
		if zr, err := zip.NewReader(bytes.NewReader(libsZip), int64(len(libsZip))); err == nil {
			for _, f := range zr.File {
				if f.FileInfo().IsDir() || !isLibFile(f.Name) {
					continue
				}
				rc, e2 := f.Open()
				if e2 != nil {
					continue
				}
				name := filepath.Base(f.Name)
				if writeLibFile(dest, name, rc) {
					n++
				}
				_ = rc.Close()
			}
		}
	}
	// 2) Fallback: DLL "trần" nhúng trong internal/ai/libs/.
	_ = fs.WalkDir(libsFS, "libs", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !isLibFile(p) {
			return nil
		}
		if rc, e2 := libsFS.Open(p); e2 == nil {
			if writeLibFile(dest, filepath.Base(p), rc) {
				n++
			}
			_ = rc.Close()
		}
		return nil
	})

	if n == 0 {
		return dest, fmt.Errorf("exe chưa được đóng gói DLL llama.cpp (libs.zip trống) — hãy chạy build.ps1 hoặc CI để tạo lại exe")
	}

	_ = os.WriteFile(filepath.Join(dest, "libs.meta"), []byte(want), 0o644)
	return dest, nil
}

// haveEmbeddedLibs kiểm tra thư mục đích đã có DLL khớp fingerprint chưa.
func haveEmbeddedLibs(dest, want string) bool {
	meta, err := os.ReadFile(filepath.Join(dest, "libs.meta"))
	if err != nil || strings.TrimSpace(string(meta)) != want {
		return false
	}
	hasDLL := false
	entries, err := os.ReadDir(dest)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() && isLibFile(e.Name()) {
			hasDLL = true
			break
		}
	}
	return hasDLL
}

// writeLibFile ghi một file thư viện (ghi qua file tạm rồi đổi tên cho an toàn).
func writeLibFile(dest, name string, r io.Reader) bool {
	tmp := filepath.Join(dest, name+".tmp")
	out := filepath.Join(dest, name)
	f, err := os.Create(tmp)
	if err != nil {
		return false
	}
	if _, err := io.Copy(f, r); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return false
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return false
	}
	if err := os.Rename(tmp, out); err != nil {
		_ = os.Remove(tmp)
		return false
	}
	return true
}
