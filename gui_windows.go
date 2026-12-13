//go:build windows

package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	wailswin "github.com/wailsapp/wails/v2/pkg/options/windows"
	syswin "golang.org/x/sys/windows"
)

func runGUI(h http.Handler, port int, dataDir string) error {
	// Keep the machine-specific WebView2 cache out of the portable data folder.
	webviewDir := filepath.Join(dataDir, "webview")
	if cache, err := os.UserCacheDir(); err == nil {
		webviewDir = filepath.Join(cache, "CollectiblesManager", "webview")
	}
	return wails.Run(&options.App{
		Title:            "收藏品管理",
		Width:            1400,
		Height:           900,
		MinWidth:         1000,
		MinHeight:        680,
		BackgroundColour: options.NewRGB(246, 244, 239),
		AssetServer:      &assetserver.Options{Handler: h},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "collectibles-manager-single-instance",
		},
		Windows: &wailswin.Options{
			WebviewUserDataPath: webviewDir,
			Theme:               wailswin.Light,
		},
	})
}

func showFatalDialog(message string) {
	if strings.Contains(strings.ToLower(message), "webview") {
		message += "\n\n请安装 Microsoft Edge WebView2 运行时：\nhttps://go.microsoft.com/fwlink/p/?LinkId=2124703\n安装后重新启动程序。"
	}
	user32 := syswin.NewLazySystemDLL("user32.dll")
	messageBox := user32.NewProc("MessageBoxW")
	title, _ := syscall.UTF16PtrFromString("收藏品管理")
	text, _ := syscall.UTF16PtrFromString(message)
	messageBox.Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), 0x10)
}
