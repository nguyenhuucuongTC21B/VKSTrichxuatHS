// Package pdfscan — trích ảnh trang nhúng từ PDF ảnh scan, thuần Go (không
// CGO). Đây là bước đầu của đường OCR (v1.1.2): PDF scan không có lớp văn
// bản, mỗi trang thực chất là 1 ảnh lớn do máy scan nhúng vào — trích ảnh đó
// ra rồi đưa cho engine viocr nhận dạng chữ.
//
// Giới hạn thiết kế (ghi rõ, không giấu):
//   - Ảnh theo QUY ƯỚC MÁY SCAN: mỗi trang = 1 ảnh lớn (DCTDecode/JPEG hoặc
//     FlateDecode thô), thứ tự object trong file = thứ tự trang.
//   - Chỉ giải mã được DCTDecode (JPEG) và FlateDecode (dựng PNG). Các nén
//     JPX (JPEG2000), CCITTFax, JBIG2 bị bỏ qua và được đếm báo lại.
//   - Ảnh nhỏ hơn minSide px (logo, con dấu, mộc) bị loại để tránh OCR nhầm
//     đối tượng nhỏ thành "trang".
package pdfscan

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
)

// MinSide — cạnh nhỏ nhất để coi là ảnh trang scan (mộc/con dấu thường < 400px).
const MinSide = 400

type imgObj struct {
	num        int // số object PDF (thứ tự file ≈ thứ tự trang)
	width      int
	height     int
	filters    []string // chuỗi filter theo thứ tự áp dụng
	bpc        int
	components int // 1 = Gray, 3 = RGB, 4 = CMYK
	data       []byte
}

var (
	objHeaderRe = regexp.MustCompile(`(?s)(\d+)\s+(\d+)\s+obj\s*(<<.*?>>)`)
	streamRe    = regexp.MustCompile(`stream\r?\n`)
)

// ExtractPageImages quét file PDF và trích các ảnh trang ra outDir với tên
// page-001.jpg / page-001.png… (đánh số theo thứ tự object). Trả về danh sách
// đường dẫn theo thứ tự trang. onPage(i, n) được gọi sau mỗi ảnh trích xong
// (n là tổng số ảnh tìm thấy — chỉ biết chính xác sau khi quét xong dict).
func ExtractPageImages(pdfPath, outDir string, onPage func(i, n int)) ([]string, error) {
	raw, err := os.ReadFile(pdfPath)
	if err != nil {
		return nil, fmt.Errorf("không đọc được file PDF: %w", err)
	}
	objs := parseImageObjects(raw)
	pages := make([]imgObj, 0, len(objs))
	skipped := 0
	for _, o := range objs {
		if o.width < MinSide || o.height < MinSide {
			skipped++
			continue // mộc, logo, khung nhỏ — không phải ảnh trang
		}
		pages = append(pages, o)
	}
	if len(pages) == 0 {
		if skipped > 0 {
			return nil, fmt.Errorf("PDF có %d ảnh nhúng nhưng đều quá nhỏ để là trang scan (min %dpx) — file có thể không phải bản scan", skipped, MinSide)
		}
		return nil, fmt.Errorf("không tìm thấy ảnh trang nào trong PDF — định dạng nén ảnh chưa hỗ trợ (JPX/CCITTFax/JBIG2) hoặc file không phải bản scan")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, err
	}
	var out []string
	for i, p := range pages {
		name, err := decodeImage(p, i+1, outDir)
		if err != nil {
			return nil, fmt.Errorf("trang %d: %w", i+1, err)
		}
		out = append(out, name)
		if onPage != nil {
			onPage(i+1, len(pages))
		}
	}
	return out, nil
}

// parseImageObjects quét toàn bộ bytes PDF, trả các object ảnh theo thứ tự file.
func parseImageObjects(raw []byte) []imgObj {
	var out []imgObj
	locs := objHeaderRe.FindAllSubmatchIndex(raw, -1)
	for _, loc := range locs {
		// Nhóm bắt: loc[2:3] = số object, loc[4:5] = số generation, loc[6:7] = dict.
		num, _ := strconv.Atoi(string(raw[loc[2]:loc[3]]))
		dictBytes := raw[loc[6]:loc[7]]
		if !bytes.Contains(dictBytes, []byte("/Image")) {
			continue
		}
		o := imgObj{num: num}
		o.width = dictInt(dictBytes, "Width")
		o.height = dictInt(dictBytes, "Height")
		o.bpc = dictInt(dictBytes, "BitsPerComponent")
		if o.bpc == 0 {
			o.bpc = 8
		}
		o.components = dictComponents(dictBytes)
		o.filters = dictFilters(dictBytes)
		// Tìm dữ liệu stream sau dict: marker "stream\n" … "endstream".
		dictEnd := loc[7]
		s := streamRe.FindIndex(raw[dictEnd:])
		if s == nil {
			continue
		}
		dataStart := dictEnd + s[1]
		dataEnd := findStreamEnd(raw, dataStart, dictInt(dictBytes, "Length"))
		if dataEnd <= dataStart {
			continue
		}
		o.data = raw[dataStart:dataEnd]
		if o.width > 0 && o.height > 0 && len(o.filters) > 0 {
			out = append(out, o)
		}
	}
	return out
}

// findStreamEnd xác định cuối stream: ưu tiên /Length nếu là số nguyên hợp lệ
// (đúng chuẩn PDF); số间接 tham chiếu object khác thì lùi về marker endstream.
func findStreamEnd(raw []byte, start, length int) int {
	if length > 0 && start+length <= len(raw) {
		after := start + length
		// Kiểm tra ngay sau Length bytes phải là endstream (có thể có EOL).
		tail := bytes.TrimLeft(raw[after:after+16], "\r\n \t")
		if bytes.HasPrefix(tail, []byte("endstream")) {
			return after
		}
	}
	idx := bytes.Index(raw[start:], []byte("endstream"))
	if idx < 0 {
		return len(raw)
	}
	// Cắt bỏ EOL trước endstream nếu có.
	end := start + idx
	for end > start && (raw[end-1] == '\n' || raw[end-1] == '\r') {
		end--
	}
	return end
}

func dictInt(dict []byte, key string) int {
	re := regexp.MustCompile(`/` + key + `\s+(\d+)`)
	m := re.FindSubmatch(dict)
	if m == nil {
		return 0
	}
	v, _ := strconv.Atoi(string(m[1]))
	return v
}

// dictFilters đọc /Filter (một tên hoặc mảng), trả theo thứ tự áp dụng.
func dictFilters(dict []byte) []string {
	m := regexp.MustCompile(`/Filter\s*(\[[^\]]*\]|/\w+)`).FindSubmatch(dict)
	if m == nil {
		return nil
	}
	s := string(m[1])
	if s[0] == '[' {
		names := regexp.MustCompile(`/(\w+)`).FindAllStringSubmatch(s, -1)
		out := make([]string, 0, len(names))
		for _, n := range names {
			out = append(out, n[1])
		}
		return out
	}
	return []string{s[1:]}
}

// dictComponents đoán số thành phần màu từ /ColorSpace.
func dictComponents(dict []byte) int {
	m := regexp.MustCompile(`/ColorSpace\s*(/\w+)`).FindSubmatch(dict)
	if m != nil {
		switch string(m[1]) {
		case "/DeviceGray", "/CalGray", "/G":
			return 1
		case "/DeviceRGB", "/CalRGB", "/RGB":
			return 3
		case "/DeviceCMYK", "/CMYK":
			return 4
		case "/ICCBased":
			// ICC stream có /N (số thành phần) — quét trong dict ICC nếu nối
			// liền; mặc định 3 (RGB) là phổ biến với máy scan.
			n := regexp.MustCompile(`/N\s+(\d+)`).FindSubmatch(dict)
			if n != nil {
				v, _ := strconv.Atoi(string(n[1]))
				if v >= 1 && v <= 4 {
					return v
				}
			}
			return 3
		}
	}
	return 3
}

// decodeImage giải mã object ảnh thành file ảnh trong outDir.
// DCTDecode → ghi thẳng .jpg; còn lại sau FlateDecode → dựng ảnh → .png.
func decodeImage(o imgObj, page int, outDir string) (string, error) {
	data := o.data
	for _, f := range o.filters {
		switch f {
		case "FlateDecode", "Fl":
			zr, err := zlib.NewReader(bytes.NewReader(data))
			if err != nil {
				return "", fmt.Errorf("zlib: %w", err)
			}
			inflated, err := io.ReadAll(io.LimitReader(zr, 1<<30))
			_ = zr.Close()
			if err != nil {
				return "", fmt.Errorf("giải nén FlateDecode: %w", err)
			}
			data = inflated
		case "DCTDecode", "DCT":
			return writeJPG(data, page, outDir)
		default:
			return "", fmt.Errorf("nén %s chưa hỗ trợ", f)
		}
	}
	// Đã hết filter mà vẫn là JPEG nhúng không khai báo DCTDecode? Kiểm tra magic.
	if len(data) > 3 && data[0] == 0xFF && data[1] == 0xD8 {
		return writeJPG(data, page, outDir)
	}
	// Dữ liệu mẫu thô (raw samples) → dựng ảnh → PNG.
	if o.bpc != 8 && o.bpc != 1 {
		return "", fmt.Errorf("BitsPerComponent %d chưa hỗ trợ (chỉ 1/8)", o.bpc)
	}
	if o.bpc == 1 {
		return writeRaw1Bit(data, o, page, outDir)
	}
	return writeRaw8Bit(data, o, page, outDir)
}

func writeJPG(data []byte, page int, outDir string) (string, error) {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return "", fmt.Errorf("dữ liệu JPEG hỏng (thiếu magic FFD8)")
	}
	// Cắt tại marker EOI (FFD9) để bỏ dữ liệu thừa nếu /Length sai.
	if eoi := bytes.Index(data, []byte{0xFF, 0xD9}); eoi > 0 && eoi+2 <= len(data) {
		data = data[:eoi+2]
	}
	p := filepath.Join(outDir, fmt.Sprintf("page-%03d.jpg", page))
	if err := os.WriteFile(p, data, 0o644); err != nil {
		return "", err
	}
	return p, nil
}

// writeRaw8Bit dựng ảnh từ mẫu thô 8 bit: Gray (1 kênh) hoặc RGB (3 kênh).
func writeRaw8Bit(data []byte, o imgObj, page int, outDir string) (string, error) {
	stride := o.width * o.components
	if o.height*stride > len(data) {
		return "", fmt.Errorf("dữ liệu %d byte không đủ cho %dx%d×%d kênh (ảnh có thể bị nén chưa hỗ trợ)",
			len(data), o.width, o.height, o.components)
	}
	var img image.Image
	if o.components == 1 {
		g := image.NewGray(image.Rect(0, 0, o.width, o.height))
		for y := 0; y < o.height; y++ {
			row := data[y*stride : (y+1)*stride]
			off := y * g.Stride
			copy(g.Pix[off:off+o.width], row[:o.width])
		}
		img = g
	} else if o.components == 3 {
		rgb := image.NewRGBA(image.Rect(0, 0, o.width, o.height))
		for y := 0; y < o.height; y++ {
			row := data[y*stride : (y+1)*stride]
			off := y * rgb.Stride
			for x := 0; x < o.width; x++ {
				rgb.Pix[off+x*4+0] = row[x*3+0]
				rgb.Pix[off+x*4+1] = row[x*3+1]
				rgb.Pix[off+x*4+2] = row[x*3+2]
				rgb.Pix[off+x*4+3] = 255
			}
		}
		img = rgb
	} else {
		return "", fmt.Errorf("ColorSpace %d kênh chưa hỗ trợ", o.components)
	}
	p := filepath.Join(outDir, fmt.Sprintf("page-%03d.png", page))
	f, err := os.Create(p)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	if err := png.Encode(f, img); err != nil {
		return "", err
	}
	return p, nil
}

// writeRaw1Bit dựng ảnh bitmap 1 bit/px (fax đen trắng), hàng đệm đủ byte.
func writeRaw1Bit(data []byte, o imgObj, page int, outDir string) (string, error) {
	rowBytes := (o.width + 7) / 8
	if o.height*rowBytes > len(data) {
		return "", fmt.Errorf("dữ liệu 1-bit không đủ: cần %d, có %d", o.height*rowBytes, len(data))
	}
	g := image.NewGray(image.Rect(0, 0, o.width, o.height))
	for y := 0; y < o.height; y++ {
		row := data[y*rowBytes : (y+1)*rowBytes]
		off := y * g.Stride
		for x := 0; x < o.width; x++ {
			bit := (row[x/8] >> (7 - uint(x%8))) & 1
			// PDF: 1 = trắng (mực đen), đảo giá trị cho gray.
			v := uint8(0)
			if bit == 1 {
				v = 255
			}
			g.Pix[off+x] = v
		}
	}
	p := filepath.Join(outDir, fmt.Sprintf("page-%03d.png", page))
	f, err := os.Create(p)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	if err := png.Encode(f, g); err != nil {
		return "", err
	}
	return p, nil
}
