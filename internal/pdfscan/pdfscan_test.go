package pdfscan

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// buildPDF ghép các object ảnh thành 1 file PDF tối giản (đúng cú pháp
// dict + stream + endstream như máy scan sinh ra).
func buildPDF(t *testing.T, objs []string) string {
	t.Helper()
	var b strings.Builder
	num := 3
	for _, o := range objs {
		b.WriteString(fmt.Sprintf("%d 0 obj\n%s\nendobj\n", num, o))
		num++
	}
	b.WriteString("%%EOF\n")
	p := filepath.Join(t.TempDir(), "scan.pdf")
	if err := os.WriteFile(p, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func jpegBytes(t *testing.T, w, h int, c color.Color) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// Trang JPEG (DCTDecode) — định dạng phổ biến nhất của máy scan.
func TestExtractDCTPages(t *testing.T) {
	j1 := jpegBytes(t, 800, 600, color.RGBA{255, 240, 240, 255})
	j2 := jpegBytes(t, 900, 700, color.RGBA{240, 255, 240, 255})
	p := buildPDF(t, []string{
		fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width 800 /Height 600 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode /Length %d >>\nstream\n%s\nendstream", len(j1), j1),
		fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width 900 /Height 700 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode /Length %d >>\nstream\n%s\nendstream", len(j2), j2),
	})
	outDir := t.TempDir()
	var pages []int
	files, err := ExtractPageImages(p, outDir, func(i, n int) { pages = append(pages, i) })
	if err != nil {
		t.Fatalf("lỗi: %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("mong đợi 2 trang, được %d", len(files))
	}
	if !strings.HasSuffix(files[0], "page-001.jpg") || !strings.HasSuffix(files[1], "page-002.jpg") {
		t.Fatalf("sai tên file: %v", files)
	}
	if len(pages) != 2 || pages[0] != 1 || pages[1] != 2 {
		t.Fatalf("callback onPage sai: %v", pages)
	}
	// File ra phải là JPEG đọc được, đúng kích thước trang 1.
	data, _ := os.ReadFile(files[0])
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("JPEG trích ra không đọc được: %v", err)
	}
	if img.Bounds().Dx() != 800 || img.Bounds().Dy() != 600 {
		t.Fatalf("sai kích thước: %v", img.Bounds())
	}
}

// Ảnh nhỏ (mộc/con dấu) phải bị loại, không thành "trang".
func TestExtractSkipsSmallImages(t *testing.T) {
	j := jpegBytes(t, 100, 80, color.Black)
	p := buildPDF(t, []string{
		fmt.Sprintf("<< /Subtype /Image /Width 100 /Height 80 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode /Length %d >>\nstream\n%s\nendstream", len(j), j),
	})
	_, err := ExtractPageImages(p, t.TempDir(), nil)
	if err == nil || !strings.Contains(err.Error(), "quá nhỏ") {
		t.Fatalf("mong đợi lỗi 'quá nhỏ', được: %v", err)
	}
}

// FlateDecode dữ liệu thô Gray 8-bit → PNG dựng đúng kích thước + giá trị pixel.
func TestExtractFlateGray(t *testing.T) {
	w, h := 500, 420
	raw := make([]byte, w*h)
	for i := range raw {
		raw[i] = byte(i % 256)
	}
	var z bytes.Buffer
	zw := zlib.NewWriter(&z)
	_, _ = zw.Write(raw)
	_ = zw.Close()
	p := buildPDF(t, []string{
		fmt.Sprintf("<< /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceGray /BitsPerComponent 8 /Filter /FlateDecode /Length %d >>\nstream\n%s\nendstream", w, h, z.Len(), z.Bytes()),
	})
	files, err := ExtractPageImages(p, t.TempDir(), nil)
	if err != nil {
		t.Fatalf("lỗi: %v", err)
	}
	if len(files) != 1 || !strings.HasSuffix(files[0], ".png") {
		t.Fatalf("mong đợi 1 file PNG, được %v", files)
	}
	f, _ := os.Open(files[0])
	img, err := png.Decode(f)
	_ = f.Close()
	if err != nil {
		t.Fatalf("PNG không đọc được: %v", err)
	}
	if img.Bounds().Dx() != w || img.Bounds().Dy() != h {
		t.Fatalf("sai kích thước: %v", img.Bounds())
	}
	g, ok := img.(*image.Gray)
	if !ok {
		t.Fatalf("mong đợi ảnh Gray")
	}
	if g.GrayAt(5, 2).Y != byte((2*w+5)%256) {
		t.Fatalf("pixel (5,2) sai: %d != %d", g.GrayAt(5, 2).Y, byte((2*w+5)%256))
	}
}

// Chuỗi filter kép [/FlateDecode /DCTDecode]: JPEG được bọc zlib bên ngoài.
func TestExtractFlateWrappedJPEG(t *testing.T) {
	j := jpegBytes(t, 600, 800, color.RGBA{200, 210, 230, 255})
	var z bytes.Buffer
	zw := zlib.NewWriter(&z)
	_, _ = zw.Write(j)
	_ = zw.Close()
	p := buildPDF(t, []string{
		fmt.Sprintf("<< /Subtype /Image /Width 600 /Height 800 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter [/FlateDecode /DCTDecode] /Length %d >>\nstream\n%s\nendstream", z.Len(), z.Bytes()),
	})
	files, err := ExtractPageImages(p, t.TempDir(), nil)
	if err != nil {
		t.Fatalf("lỗi: %v", err)
	}
	if len(files) != 1 || !strings.HasSuffix(files[0], ".jpg") {
		t.Fatalf("mong đợi 1 file jpg, được %v", files)
	}
	data, _ := os.ReadFile(files[0])
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		t.Fatalf("file ra không phải JPEG")
	}
}

// File không phải PDF / không có ảnh → lỗi thân thiện.
func TestExtractRejectsGarbage(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sai.pdf")
	_ = os.WriteFile(p, []byte("đây không phải PDF"), 0o644)
	_, err := ExtractPageImages(p, t.TempDir(), nil)
	if err == nil {
		t.Fatalf("phải báo lỗi khi không có ảnh trang")
	}
}
