// Package report xuất dữ liệu dạng bảng ra file Excel (.xlsx) thuần Go
// bằng excelize: header đậm có nền màu, viền, độ rộng cột tự đặt, đóng băng dòng đầu.
package report

import (
	"fmt"

	"github.com/xuri/excelize/v2"
)

// WriteTable ghi một bảng: sheet + headers + các dòng dữ liệu.
// widths: độ rộng từng cột (có thể rỗng — khi đó dùng mặc định theo loại nội dung).
func WriteTable(path, sheet string, headers []string, rows [][]string, widths []float64) error {
	if sheet == "" {
		sheet = "KetQua"
	}
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	// Đổi tên sheet mặc định thay vì tạo thêm để file sạch.
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return fmt.Errorf("không đặt được tên sheet: %w", err)
	}

	// ---- Dòng tiêu đề ----
	for c, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(c+1, 1)
		if err := f.SetCellValue(sheet, cell, h); err != nil {
			return err
		}
	}

	headStyle, err := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Size: 12, Color: "#FFFFFF"},
		Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"#1F4E79"}},
		Alignment: &excelize.Alignment{
			Horizontal: "center", Vertical: "center", WrapText: true,
		},
		Border: []excelize.Border{
			{Type: "left", Style: 1, Color: "#7F7F7F"},
			{Type: "right", Style: 1, Color: "#7F7F7F"},
			{Type: "top", Style: 1, Color: "#7F7F7F"},
			{Type: "bottom", Style: 1, Color: "#7F7F7F"},
		},
	})
	if err != nil {
		return err
	}
	lastCol, _ := excelize.CoordinatesToCellName(len(headers), 1)
	if err := f.SetCellStyle(sheet, "A1", lastCol, headStyle); err != nil {
		return err
	}
	if err := f.SetRowHeight(sheet, 1, 26); err != nil {
		return err
	}

	// ---- Dòng dữ liệu ----
	dataStyle, err := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Size: 11},
		Alignment: &excelize.Alignment{
			Vertical: "top", WrapText: true,
		},
		Border: []excelize.Border{
			{Type: "left", Style: 1, Color: "#BFBFBF"},
			{Type: "right", Style: 1, Color: "#BFBFBF"},
			{Type: "top", Style: 1, Color: "#BFBFBF"},
			{Type: "bottom", Style: 1, Color: "#BFBFBF"},
		},
	})
	if err != nil {
		return err
	}
	altStyle, err := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Size: 11},
		Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"#EAF1F8"}},
		Alignment: &excelize.Alignment{
			Vertical: "top", WrapText: true,
		},
		Border: []excelize.Border{
			{Type: "left", Style: 1, Color: "#BFBFBF"},
			{Type: "right", Style: 1, Color: "#BFBFBF"},
			{Type: "top", Style: 1, Color: "#BFBFBF"},
			{Type: "bottom", Style: 1, Color: "#BFBFBF"},
		},
	})
	if err != nil {
		return err
	}

	for r, row := range rows {
		rowIdx := r + 2
		for c := 0; c < len(headers); c++ {
			cell, _ := excelize.CoordinatesToCellName(c+1, rowIdx)
			v := ""
			if c < len(row) {
				v = row[c]
			}
			if err := f.SetCellValue(sheet, cell, v); err != nil {
				return err
			}
		}
		endCol, _ := excelize.CoordinatesToCellName(len(headers), rowIdx)
		style := dataStyle
		if r%2 == 1 {
			style = altStyle
		}
		if err := f.SetCellStyle(sheet, fmt.Sprintf("A%d", rowIdx), endCol, style); err != nil {
			return err
		}
	}

	// ---- Độ rộng cột ----
	for c := 1; c <= len(headers); c++ {
		w := 24.0
		if c-1 < len(widths) && widths[c-1] > 0 {
			w = widths[c-1]
		}
		col, _ := excelize.ColumnNumberToName(c)
		if err := f.SetColWidth(sheet, col, col, w); err != nil {
			return err
		}
	}

	// ---- Đóng băng dòng tiêu đề ----
	if err := f.SetPanes(sheet, &excelize.Panes{
		Freeze:      true,
		YSplit:      1,
		TopLeftCell: "A2",
		ActivePane:  "bottomLeft",
	}); err != nil {
		return err
	}

	if err := f.SaveAs(path); err != nil {
		return fmt.Errorf("không ghi được file Excel: %w", err)
	}
	return nil
}
