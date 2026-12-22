// Command ffi_probe xác minh trình tự gọi ffi của yzma binding (chỉ dùng khi
// phát triển, không nằm trong exe đóng gói):
//
//	go run ./tools/ffi_probe bad  <thư-mục-lib>   # LogSet TRƯỚC Load (cũ, lỗi)
//	go run ./tools/ffi_probe good <thư-mục-lib>   # Load → Init → LogSet (mới)
//
// Mode "bad" phải crash/fatal; mode "good" phải in PROBE-OK.
package main

import (
	"fmt"
	"os"

	"github.com/hybridgroup/yzma/pkg/llama"
)

func main() {
	mode := os.Args[1]
	dir := os.Args[2]

	if mode == "bad" {
		// Trình tự CŨ: LogSet trước Load → logSetFunc chưa được resolve.
		llama.LogSet(llama.LogSilent())
		if err := llama.Load(dir); err != nil {
			fmt.Println("load err:", err)
			os.Exit(2)
		}
		if err := llama.Init(); err != nil {
			fmt.Println("init err:", err)
			os.Exit(3)
		}
		fmt.Println("PROBE-OK (bad order survived — bất ngờ!)")
		return
	}

	// Trình tự MỚI: Load → Init → LogSet.
	if err := llama.Load(dir); err != nil {
		fmt.Println("load err:", err)
		os.Exit(2)
	}
	if err := llama.Init(); err != nil {
		fmt.Println("init err:", err)
		os.Exit(3)
	}
	llama.LogSet(llama.LogSilent())
	fmt.Println("PROBE-OK")
}
