package docx

// ocrdocx.go — viết file Word từ nội dung OCR đã nhận dạng (v1.1.3, tính năng
// "Xuất Word sau khi OCR" Bước 1.1). Thuần Go, không dùng mẫu .docx: dựng
// document.xml tối giản chuẩn OOXML — khổ A4, lề theo Nghị định 30/2020/NĐ-CP
// (trái 3cm, phải 1,5cm, trên/dưới 2,5cm), chữ Times New Roman 13pt, mỗi dòng
// OCR = 1 đoạn, ngắt trang giữa các trang.
//
// Khi nào dùng đường này: xuất LẠI file Word từ nội dung OCR đã có trong phiên
// (không cần OCR lại). Lần OCR đầu tiên, viocr tự viết .docx qua cờ --docx
// (internal/ocr.BuildArgs) — hai đường cho cùng một sản phẩm.

import (
	"archive/zip"
	"fmt"
	"os"
	"strings"
)

const (
	ocrFont  = "Times New Roman"
	ocrSize  = "26" // half-points = 13pt
	xmlHdr   = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`
	ctTypes  = xmlHdr + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Default Extension="xml" ContentType="application/xml"/>` +
		`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>` +
		`</Types>`
	rootRels = xmlHdr + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>` +
		`</Relationships>`
	sectPrA4 = `<w:sectPr><w:pgSz w:w="11906" w:h="16838"/>` +
		`<w:pgMar w:top="1417" w:right="850" w:bottom="1417" w:left="1701" w:header="708" w:footer="708" w:gutter="0"/></w:sectPr>`
)

// xmlEscape — escape ký tự đặc biệt XML cho nội dung văn bản.
func xmlEscape(s string) string {
	r := strings.NewReplacer(
		"&", "&amp;", "<", "&lt;", ">", "&gt;",
		`"`, "&quot;", "'", "&apos;",
	)
	return r.Replace(s)
}

// ocrRunPr — thuộc tính chữ cố định cho run nội dung OCR.
const ocrRunPr = `<w:rPr><w:rFonts w:ascii="` + ocrFont + `" w:hAnsi="` + ocrFont + `"/>` +
	`<w:sz w:val="` + ocrSize + `"/><w:szCs w:val="` + ocrSize + `"/></w:rPr>`

// ocrPara dựng 1 đoạn văn từ 1 dòng OCR (dòng rỗng → đoạn trống, giữ bố cục).
func ocrPara(line string) string {
	if line == "" {
		return `<w:p/>`
	}
	return `<w:p><w:r>` + ocrRunPr + `<w:t xml:space="preserve">` + xmlEscape(line) + `</w:t></w:r></w:p>`
}

// WritePlainDocx viết file .docx từ nội dung OCR: pages[trang][dòng].
// Trả về đường dẫn đã ghi. Lỗi khi toàn bộ nội dung rỗng (không có gì để xuất).
func WritePlainDocx(pages [][]string, path string) (string, error) {
	var b strings.Builder
	b.WriteString(xmlHdr)
	b.WriteString(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`)
	total := 0
	for i, lines := range pages {
		if i > 0 {
			b.WriteString(`<w:p><w:r>` + ocrRunPr + `<w:br w:type="page"/></w:r></w:p>`)
		}
		for _, ln := range lines {
			b.WriteString(ocrPara(ln))
			if strings.TrimSpace(ln) != "" {
				total++ // chỉ đếm dòng có nội dung — toàn trang rỗng là lỗi
			}
		}
	}
	if total == 0 {
		return "", fmt.Errorf("nội dung OCR trống — không có gì để xuất Word")
	}
	b.WriteString(sectPrA4)
	b.WriteString(`</w:body></w:document>`)

	f, err := os.Create(path)
	if err != nil {
		return "", fmt.Errorf("không tạo được file %s: %w", path, err)
	}
	zw := zip.NewWriter(f)
	// [Content_Types].xml đặt entry đầu — quy ước OOXML.
	if err := addZipEntry(zw, "[Content_Types].xml", ctTypes); err != nil {
		_ = zw.Close()
		_ = f.Close()
		return "", err
	}
	if err := addZipEntry(zw, "_rels/.rels", rootRels); err != nil {
		_ = zw.Close()
		_ = f.Close()
		return "", err
	}
	if err := addZipEntry(zw, "word/document.xml", b.String()); err != nil {
		_ = zw.Close()
		_ = f.Close()
		return "", err
	}
	if err := zw.Close(); err != nil {
		_ = f.Close()
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	return path, nil
}

func addZipEntry(zw *zip.Writer, name, content string) error {
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = w.Write([]byte(content))
	return err
}
