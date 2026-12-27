package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"

	"collectibles-manager/internal/api"
	"collectibles-manager/internal/logging"
	"collectibles-manager/internal/service"
	"collectibles-manager/internal/store"
	"collectibles-manager/web"
)

// version is overridden at build time with -ldflags "-X main.version=...".
var version = "1.2.21"

func main() {
	dataFlag := flag.String("data", "", "数据目录（默认：exe 同级 data/，不可写时使用用户配置目录）")
	portFlag := flag.Int("port", 8787, "开发模式监听端口（仅非 Windows 构建）")
	_ = flag.Bool("serve", false, "以浏览器模式运行（开发用）")
	flag.Parse()

	dataDir, err := resolveDataDir(*dataFlag)
	if err != nil {
		fatal("无法初始化数据目录", err)
	}
	st, err := store.Open(dataDir)
	if err != nil {
		fatal("无法打开数据库", err)
	}
	defer st.Close()

	logging.SetVerbose(st.GetSetting("verbose_log", "0") == "1")
	logger := setupLogger(st.DataDir)
	if logging.Verbose() {
		logger.Printf("收藏品管理 %s 启动，数据目录 %s", version, st.DataDir)
	}

	svc := service.New(st, version)
	srv := api.New(svc, web.FS, version, logger)
	defer srv.LAN.Stop()
	if err := srv.ApplyLAN(); err != nil {
		logger.Printf("局域网服务启动失败：%v", err)
	}

	// Keep a rolling backup; empty databases are not worth copying.
	go func() {
		var count int
		if err := st.DB.QueryRow("SELECT COUNT(*) FROM items").Scan(&count); err == nil && count > 0 {
			if name, err := st.Backup("auto"); err == nil {
				logger.Printf("自动备份：%s", name)
			}
		}
	}()

	if err := runGUI(srv.Handler(), *portFlag, st.DataDir); err != nil {
		logger.Printf("退出：%v", err)
		fatal("程序无法启动", err)
	}
}

func setupLogger(dataDir string) *log.Logger {
	logDir := filepath.Join(dataDir, "logs")
	_ = os.MkdirAll(logDir, 0o755)
	logPath := filepath.Join(logDir, "app.log")
	if info, err := os.Stat(logPath); err == nil && info.Size() > 8<<20 {
		_ = os.Rename(logPath, filepath.Join(logDir, "app.old.log"))
	}
	file, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		logger := log.New(os.Stderr, "", log.LstdFlags)
		return logger
	}
	out := io.MultiWriter(file, os.Stderr)
	logger := log.New(out, "", log.LstdFlags)
	// Wails and the capture package write through the standard logger. Keep
	// errors and backups, but hide verbose diagnostics unless enabled.
	log.SetOutput(verboseFilter{w: out})
	log.SetFlags(log.LstdFlags)
	return logger
}

type verboseFilter struct{ w io.Writer }

func (f verboseFilter) Write(p []byte) (int, error) {
	if !logging.Verbose() {
		s := string(p)
		if strings.Contains(s, "Environment created successfully") || strings.Contains(s, "screenshot ") {
			return len(p), nil
		}
	}
	return f.w.Write(p)
}

// resolveDataDir prefers a portable data/ folder next to the executable and
// falls back to the per-user config directory when that location is read-only.
func resolveDataDir(explicit string) (string, error) {
	if explicit != "" {
		return filepath.Abs(explicit)
	}
	if env := os.Getenv("CM_DATA_DIR"); env != "" {
		return filepath.Abs(env)
	}
	exe, err := os.Executable()
	if err == nil {
		candidate := filepath.Join(filepath.Dir(exe), "data")
		if isWritable(candidate) {
			return candidate, nil
		}
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(configDir, "CollectiblesManager", "data"), nil
}

func isWritable(dir string) bool {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false
	}
	probe := filepath.Join(dir, ".write-test")
	file, err := os.Create(probe)
	if err != nil {
		return false
	}
	file.Close()
	_ = os.Remove(probe)
	return true
}

func fatal(title string, err error) {
	message := fmt.Sprintf("%s\n\n%v", title, err)
	fmt.Fprintln(os.Stderr, message)
	showFatalDialog(message)
	os.Exit(1)
}
