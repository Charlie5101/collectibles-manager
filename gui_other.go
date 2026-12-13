//go:build !windows

package main

import (
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"time"
)

func runGUI(h http.Handler, port int, dataDir string) error {
	var ln net.Listener
	var err error
	for candidate := port; candidate < port+10; candidate++ {
		ln, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", candidate))
		if err == nil {
			break
		}
	}
	if ln == nil {
		return fmt.Errorf("无法监听本地端口: %w", err)
	}
	url := "http://" + ln.Addr().String()
	fmt.Printf("开发模式：%s\n数据目录：%s\n", url, dataDir)
	go func() {
		time.Sleep(300 * time.Millisecond)
		_ = exec.Command("xdg-open", url).Start()
	}()
	server := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second}
	return server.Serve(ln)
}

func showFatalDialog(message string) {}
