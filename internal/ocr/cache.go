package ocr

// cache.go — cache kết quả OCR theo hash SHA-256 của file PDF (v1.1.4):
// file giống hệt về nội dung (cùng hash) ở phiên sau sẽ dùng lại kết quả
// đã nhận dạng, không OCR lại — tiết kiệm ~5s/trang trên máy CPU.
// Vị trí lưu: <cfgDir>/ocr-cache/<hash>.json. Bản ghi kèm version ứng dụng
// và version engine viocr để không dùng kết quả cũ sau khi nâng cấp.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// CacheEntry là bản ghi cache OCR của 1 file PDF.
type CacheEntry struct {
	AppVersion string       `json:"appVersion"` // version VKST lúc OCR (cấu trúc PageResult có thể đổi giữa các bản)
	Engine     string       `json:"engine"`     // version viocr lúc OCR (rỗng nếu không biết)
	Name       string       `json:"name"`       // tên file PDF gốc
	Pages      []PageResult `json:"pages"`      // kết quả từng trang (đường dẫn ảnh không lưu — chỉ dùng Lines)
	Ratio      float64      `json:"ratio"`      // tỉ lệ âm tiết hợp lệ
	TextLen    int          `json:"textLen"`
	DocxPath   string       `json:"docxPath,omitempty"` // file Word viocr đã viết cạnh PDF (kiểm tra tồn tại khi dùng lại)
	Ts         int64        `json:"ts"`                 // thời điểm tạo (unix)
}

// FileHash tính SHA-256 của file, đọc theo khối 1MB (an toàn với PDF lớn).
func FileHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.CopyBuffer(h, f, make([]byte, 1<<20)); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// CachePath — vị trí file cache của 1 hash.
func CachePath(cfgDir, hash string) string {
	return filepath.Join(cfgDir, "ocr-cache", hash+".json")
}

// SaveCache ghi kết quả OCR vào cache (ghi file tạm + rename để không hỏng
// cache nếu ứng dụng tắt giữa chừng).
func SaveCache(cfgDir, hash string, e CacheEntry) error {
	if hash == "" || cfgDir == "" {
		return fmt.Errorf("thiếu đường dẫn cache")
	}
	e.Ts = time.Now().Unix()
	dir := filepath.Join(cfgDir, "ocr-cache")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "tmp-*")
	if err != nil {
		return err
	}
	p := tmp.Name()
	if _, err := tmp.Write(b); err != nil {
		_ = tmp.Close()
		_ = os.Remove(p)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(p)
		return err
	}
	if err := os.Rename(p, CachePath(cfgDir, hash)); err != nil {
		_ = os.Remove(p)
		return err
	}
	return nil
}

// LoadCache đọc cache; chỉ chấp nhận khi KHỚP version ứng dụng (cấu trúc
// dữ liệu có thể đổi giữa các bản VKST) và khớp version engine khi cả hai
// đều biết (engine mới OCR tốt hơn → nên OCR lại cho chất lượng tốt hơn).
// Trả (nil, false) khi cache miss.
func LoadCache(cfgDir, hash, appVersion, engine string) (*CacheEntry, bool) {
	if hash == "" || cfgDir == "" {
		return nil, false
	}
	b, err := os.ReadFile(CachePath(cfgDir, hash))
	if err != nil {
		return nil, false
	}
	var e CacheEntry
	if err := json.Unmarshal(b, &e); err != nil {
		return nil, false
	}
	if e.AppVersion != appVersion {
		return nil, false
	}
	if e.Engine != "" && engine != "" && e.Engine != engine {
		return nil, false
	}
	if len(e.Pages) == 0 {
		return nil, false
	}
	return &e, true
}
