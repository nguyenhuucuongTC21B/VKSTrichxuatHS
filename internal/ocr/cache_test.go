package ocr

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// cache_test.go — cache OCR theo hash SHA-256 (v1.1.4): cùng nội dung file →
// cùng hash → load lại được; đổi version app/engine → cache miss (OCR lại).

func writeTestPDF(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "tai-lieu.pdf")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestFileHashStableAndDistinct(t *testing.T) {
	a := writeTestPDF(t, "nội dung hồ sơ thử nghiệm 1")
	b := writeTestPDF(t, "nội dung hồ sơ thử nghiệm 2")
	ha1, err := FileHash(a)
	if err != nil {
		t.Fatalf("lỗi: %v", err)
	}
	ha2, _ := FileHash(a)
	hb, _ := FileHash(b)
	if ha1 != ha2 {
		t.Fatalf("cùng file phải cùng hash: %s != %s", ha1, ha2)
	}
	if ha1 == hb {
		t.Fatalf("khác nội dung phải khác hash")
	}
	if len(ha1) != 64 || strings.ContainsAny(ha1, "ghijklmnopqrstuvwxyz") {
		t.Fatalf("hash phải là hex SHA-256 64 ký tự: %s", ha1)
	}
}

func TestCacheRoundTrip(t *testing.T) {
	cfg := t.TempDir()
	ce := CacheEntry{
		AppVersion: "1.1.4", Engine: "viocr 3.0.0-alpha", Name: "ho-so-01.pdf",
		Pages: []PageResult{
			{File: "page-001.jpg", Lines: []string{"ỦY BAN NHÂN DÂN", "Tờ trình số 25/TTr"}, Ms: 1200},
			{File: "page-002.jpg", Lines: []string{"Tổng kinh phí: 12.500.000 đồng"}, Ms: 900},
		},
		Ratio: 0.98, TextLen: 55, DocxPath: "/x/ho-so-01-ocr.docx",
	}
	if err := SaveCache(cfg, "abc123", ce); err != nil {
		t.Fatalf("SaveCache lỗi: %v", err)
	}
	got, ok := LoadCache(cfg, "abc123", "1.1.4", "viocr 3.0.0-alpha")
	if !ok {
		t.Fatalf("cache hit phải thành công")
	}
	if len(got.Pages) != 2 || got.Pages[0].Lines[0] != "ỦY BAN NHÂN DÂN" || got.Ratio != 0.98 {
		t.Fatalf("nội dung khôi phục sai: %+v", got)
	}
	if got.Ts == 0 {
		t.Fatalf("thiếu dấu thời gian tạo")
	}
}

// Khác version ứng dụng → miss (cấu trúc dữ liệu có thể đổi giữa các bản).
func TestCacheMissOnVersionChange(t *testing.T) {
	cfg := t.TempDir()
	_ = SaveCache(cfg, "k1", CacheEntry{AppVersion: "1.1.4", Pages: []PageResult{{Lines: []string{"x"}}}})
	if _, ok := LoadCache(cfg, "k1", "1.2.0", ""); ok {
		t.Fatalf("khác version app phải miss")
	}
	if _, ok := LoadCache(cfg, "k1", "1.1.4", ""); !ok {
		t.Fatalf("cùng version + engine trống phải hit")
	}
}

// Engine mới (OCR tốt hơn) → nên OCR lại → miss.
func TestCacheMissOnEngineUpgrade(t *testing.T) {
	cfg := t.TempDir()
	_ = SaveCache(cfg, "k2", CacheEntry{AppVersion: "1.1.4", Engine: "viocr 3.0.0-alpha", Pages: []PageResult{{Lines: []string{"x"}}}})
	if _, ok := LoadCache(cfg, "k2", "1.1.4", "viocr 3.1.0"); ok {
		t.Fatalf("engine nâng cấp phải miss để OCR lại với chất lượng mới")
	}
}

// Cache hỏng / hash lạ / nội dung rỗng → miss an toàn.
func TestCacheMissOnGarbage(t *testing.T) {
	cfg := t.TempDir()
	_ = os.MkdirAll(filepath.Join(cfg, "ocr-cache"), 0o755)
	_ = os.WriteFile(CachePath(cfg, "broken"), []byte("không phải json"), 0o644)
	if _, ok := LoadCache(cfg, "broken", "1.1.4", ""); ok {
		t.Fatalf("cache hỏng phải miss")
	}
	_ = SaveCache(cfg, "empty", CacheEntry{AppVersion: "1.1.4"})
	if _, ok := LoadCache(cfg, "empty", "1.1.4", ""); ok {
		t.Fatalf("cache không có trang nào phải miss")
	}
	if _, ok := LoadCache(cfg, "", "1.1.4", ""); ok {
		t.Fatalf("hash rỗng phải miss")
	}
}
