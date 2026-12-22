package main

import (
	"embed"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"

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

// setupLogging ghi log ra %AppData%\VKSTrichxuatHS\app.log (kèm stderr khi có
// console). Đây là ứng dụng GUI không có cửa sổ console — nếu process chết sớm
// khi khởi động thì log file là dấu vết duy nhất để chẩn đoán.
func setupLogging() {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = os.TempDir()
	}
	dir = filepath.Join(dir, "VKSTrichxuatHS")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, "app.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	log.SetOutput(io.MultiWriter(f, os.Stderr))
	log.SetFlags(log.Ldate | log.Ltime)
}

func main() {
	setupLogging()
	log.Printf("boot: VKSTrichxuatHS %s start (PID %d, %s)", AppVersion, os.Getpid(), runtime.Version())
	defer func() {
		if r := recover(); r != nil {
			log.Printf("FATAL: panic trong main: %v\n%s", r, debug.Stack())
		}
	}()

	// Serve frontend/ làm thư mục gốc của asset server: "/" -> index.html
	frontendFS, err := fs.Sub(assets, "frontend")
	if err != nil {
		log.Printf("FATAL: %v", err)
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
		log.Printf("FATAL: wails.Run trả về lỗi: %v", err)
		log.Fatal(err)
	}
	log.Printf("boot: thoát bình thường")
}
