package main

import (
	"embed"
	"fmt"
	"io/fs"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

// Frontend thuần HTML/CSS/JS nằm ngay trong thư mục frontend/ (không cần npm,
// không có bước build node). Toàn bộ được nhúng vào exe bằng go:embed.
//
//go:embed all:frontend
var assets embed.FS

// AppVersion là phiên bản ứng dụng, hiển thị ở giao diện và trong log.
const AppVersion = "1.0.0"

func main() {
	// Serve frontend/ làm thư mục gốc của asset server: "/" -> index.html
	frontendFS, err := fs.Sub(assets, "frontend")
	if err != nil {
		log.Fatal(err)
	}

	app := NewApp()

	err = wails.Run(&options.App{
		Title:     "VKS Trích xuất Hồ sơ — AI cục bộ (offline)",
		Width:     1280,
		Height:    840,
		MinWidth:  1040,
		MinHeight: 700,
		AssetServer: &assetserver.Options{
			Assets: frontendFS,
		},
		OnStartup:  app.startup,
		OnShutdown: app.shutdown,
		Bind: []interface{}{
			app,
		},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			DisableWindowIcon:    false,
		},
	})
	if err != nil {
		fmt.Println(err)
		log.Fatal(err)
	}
}
