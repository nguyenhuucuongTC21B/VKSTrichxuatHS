// dumppreview: công cụ dev — in cấu trúc PreviewDoc của 1 file .docx ra JSON
// (dùng để kiểm tra khung "Xem trước Word" của giao diện không cần chạy app).
//   go run ./tools/dumppreview <file.docx> [out.json]
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"vkstrichxuaths/internal/docx"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "cú pháp: dumppreview <file.docx> [out.json]")
		os.Exit(2)
	}
	t, err := docx.Load(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "lỗi:", err)
		os.Exit(1)
	}
	pv := t.Preview()
	data, _ := json.MarshalIndent(pv, "", "  ")
	out := os.Stdout
	if len(os.Args) > 2 {
		f, err := os.Create(os.Args[2])
		if err != nil {
			fmt.Fprintln(os.Stderr, "lỗi:", err)
			os.Exit(1)
		}
		defer func() { _ = f.Close() }()
		out = f
	}
	_, _ = out.Write(data)
	_, _ = out.WriteString("\n")
	fmt.Fprintf(os.Stderr, "blocks=%d numPH=%d page=%.1fx%.1fcm margin=%.1f/%.1f/%.1f/%.1f\n",
		len(pv.Blocks), pv.NumPH, pv.PageW, pv.PageH, pv.MarginT, pv.MarginR, pv.MarginB, pv.MarginL)
}
