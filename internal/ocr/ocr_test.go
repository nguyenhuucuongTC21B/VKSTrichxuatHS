package ocr

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const sampleNDJSON = `{"file":"page-001.jpg","width":800,"height":600,"lines":["Kính gửi: Ủy ban nhân dân","Về việc: đề xuất"],"results":[],"ms":1200.5}
dòng rác không phải JSON
{"file":"page-002.jpg","width":900,"height":700,"lines":["Số: 25/TTr"],"results":[],"ms":900}
`

// parseNDJSON phải đọc đúng từng ảnh, bỏ qua dòng rác, giữ thứ tự.
func TestParseNDJSON(t *testing.T) {
	var got []int
	pages, err := parseNDJSON(strings.NewReader(sampleNDJSON), 2, func(i, n int) { got = append(got, i) })
	if err != nil {
		t.Fatalf("lỗi: %v", err)
	}
	if len(pages) != 2 {
		t.Fatalf("mong đợi 2 trang, được %d", len(pages))
	}
	if pages[0].Lines[0] != "Kính gửi: Ủy ban nhân dân" || pages[1].Lines[0] != "Số: 25/TTr" {
		t.Fatalf("sai nội dung: %+v", pages)
	}
	if pages[0].Width != 800 || pages[0].Ms != 1200.5 {
		t.Fatalf("sai metadata trang 1: %+v", pages[0])
	}
	if len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Fatalf("callback sai: %v", got)
	}
}

// BuildArgs — hợp đồng giao tiếp với viocr CLI: --json --quiet trước, --docx
// (khi có) kèm đường dẫn, ảnh ở cuối.
func TestBuildArgs(t *testing.T) {
	imgs := []string{"a.jpg", "b.png"}
	got := BuildArgs(imgs, "")
	want := []string{"--json", "--quiet", "a.jpg", "b.png"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("BuildArgs không có docx: %v", got)
	}
	got = BuildArgs(imgs, "/tmp/ra.docx")
	want = []string{"--json", "--quiet", "--docx", "/tmp/ra.docx", "a.jpg", "b.png"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("BuildArgs có docx sai: %v", got)
	}
}

// JoinText ghép trang bằng dòng trống kép, bỏ trang trống.
func TestJoinText(t *testing.T) {
	pages := []PageResult{
		{Lines: []string{"Trang một", "dòng hai"}, Ms: 1},
		{Lines: []string{}, Ms: 1},          // trang trống bị bỏ
		{Lines: []string{"Trang ba"}, Ms: 1},
	}
	out := JoinText(pages)
	want := "Trang một\ndòng hai\n\nTrang ba"
	if out != want {
		t.Fatalf("JoinText sai:\n%q\nmong đợi:\n%q", out, want)
	}
}

// Locate phải tìm được exe đặt cạnh "exe chính" (mô phỏng bằng file thật).
func TestLocateFindsNextToApp(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "viocr.exe")
	if err := os.WriteFile(p, []byte("fake"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Mô phỏng: cfgDir rỗng; truyền dir như "thư mục exe" qua os.Executable
	// không được phép sửa — nên test logic qua đường dẫn người dùng.
	cfg := t.TempDir()
	if err := SavePath(cfg, p); err != nil {
		t.Fatalf("SavePath lỗi: %v", err)
	}
	info := Locate(cfg)
	if !info.Found || info.Path != p {
		t.Fatalf("Locate phải tìm thấy qua path đã lưu, được: %+v", info)
	}
}

// Locate khi không có gì → Found=false, không panic.
func TestLocateNotFound(t *testing.T) {
	info := Locate(filepath.Join(t.TempDir(), "không-tồn-tại"))
	if info.Found {
		t.Fatalf("mong đợi Found=false")
	}
}

// Run với exe không tồn tại → lỗi thân thiện.
func TestRunMissingExe(t *testing.T) {
	_, err := Run(context.Background(), filepath.Join(t.TempDir(), "viocr.exe"),
		[]string{"a.jpg"}, "", nil)
	if err == nil || !strings.Contains(err.Error(), "không chạy được") {
		t.Fatalf("mong đợi lỗi 'không chạy được', được: %v", err)
	}
}

// Integration thật (chỉ chạy khi có viocr-linux binary cạnh repo, không có
// model vẫn chạy được đường --version): gate bằng biến môi trường.
func TestVersionRealBinary(t *testing.T) {
	exe := os.Getenv("VIOCR_TEST_BIN")
	if exe == "" {
		t.Skip("VIOCR_TEST_BIN chưa đặt — bỏ qua test tích hợp")
	}
	if _, err := os.Stat(exe); err != nil {
		t.Skip("binary không tồn tại")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	v := Version(ctx, exe)
	if !strings.Contains(v, "viocr") {
		t.Fatalf("--version trả không đúng: %q", v)
	}
}
