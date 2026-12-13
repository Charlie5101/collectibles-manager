package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"collectibles-manager/internal/capture"
	"collectibles-manager/internal/service"
)

// Server exposes the JSON API and the embedded web UI.
type Server struct {
	Svc     *service.Service
	Web     fs.FS
	Version string
	LAN     *LANManager
	Logger  *log.Logger
	// Capture is overridable for tests; the desktop app dispatches to the
	// system snipping tool or the built-in overlay depending on the setting.
	Capture func(context.Context, string) ([]byte, error)
}

// New creates an API server.
func New(svc *service.Service, webFS fs.FS, version string, logger *log.Logger) *Server {
	if logger == nil {
		logger = log.Default()
	}
	return &Server{
		Svc:     svc,
		Web:     webFS,
		Version: version,
		LAN:     &LANManager{},
		Logger:  logger,
		Capture: capture.Snip,
	}
}

// Handler builds the route table.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/meta", s.handleMeta)
	mux.HandleFunc("GET /api/facets", s.handleFacets)

	mux.HandleFunc("GET /api/items", s.handleListItems)
	mux.HandleFunc("POST /api/items", s.handleCreateItem)
	mux.HandleFunc("PUT /api/items/order", s.handleReorderItems)
	mux.HandleFunc("POST /api/items/bulk-rename", s.handleBulkRename)
	mux.HandleFunc("GET /api/items/{id}", s.handleGetItem)
	mux.HandleFunc("PUT /api/items/{id}", s.handleUpdateItem)
	mux.HandleFunc("DELETE /api/items/{id}", s.handleDeleteItem)
	mux.HandleFunc("POST /api/items/{id}/payments", s.handleCreatePayment)
	mux.HandleFunc("POST /api/items/{id}/images", s.handleUploadImages)
	mux.HandleFunc("POST /api/items/{id}/screenshot", s.handleScreenshot)

	mux.HandleFunc("PUT /api/payments/{id}", s.handleUpdatePayment)
	mux.HandleFunc("DELETE /api/payments/{id}", s.handleDeletePayment)
	mux.HandleFunc("DELETE /api/images/{id}", s.handleDeleteImage)
	mux.HandleFunc("PUT /api/images/{id}/primary", s.handleSetPrimaryImage)
	mux.HandleFunc("GET /media/{name}", s.handleMedia)

	mux.HandleFunc("GET /api/stats", s.handleStats)
	mux.HandleFunc("GET /api/currencies", s.handleListCurrencies)
	mux.HandleFunc("POST /api/currencies", s.handleUpsertCurrency)
	mux.HandleFunc("DELETE /api/currencies/{code}", s.handleDeleteCurrency)
	mux.HandleFunc("POST /api/rates/refresh", s.handleRefreshRates)

	mux.HandleFunc("GET /api/settings", s.handleGetSettings)
	mux.HandleFunc("PUT /api/settings", s.handleSaveSettings)
	mux.HandleFunc("POST /api/backup", s.handleBackup)
	mux.HandleFunc("GET /api/backups", s.handleListBackups)
	mux.HandleFunc("GET /api/export.csv", s.handleExportCSV)
	mux.HandleFunc("POST /api/export", s.handleExportFile)

	mux.HandleFunc("/", s.handleStatic)

	return s.recoverer(s.logger(s.securityHeaders(mux)))
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": s.Version})
}

func (s *Server) handleMeta(w http.ResponseWriter, r *http.Request) {
	meta, err := s.Svc.Meta()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, meta)
}

func (s *Server) handleFacets(w http.ResponseWriter, r *http.Request) {
	facets, err := s.Svc.Store.Facets()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, facets)
}

// ApplyLAN starts or stops the optional LAN listener based on saved settings.
func (s *Server) ApplyLAN() error {
	settings, err := s.Svc.Settings()
	if err != nil {
		return err
	}
	return s.LAN.Apply(settings.LANEnabled, settings.LANPort, settings.LANToken, s.Handler())
}

// LANManager owns the optional 0.0.0.0 listener.
type LANManager struct {
	mu  sync.Mutex
	srv *http.Server
	ln  net.Listener
	err string
}

// Apply (re)starts the LAN listener.
func (m *LANManager) Apply(enabled bool, port int, token string, handler http.Handler) error {
	m.Stop()
	if !enabled {
		m.mu.Lock()
		m.err = ""
		m.mu.Unlock()
		return nil
	}
	if port <= 0 || port > 65535 {
		port = 8787
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", port))
	if err != nil {
		m.mu.Lock()
		m.err = err.Error()
		m.mu.Unlock()
		return err
	}
	srv := &http.Server{
		Handler:           tokenAuth(handler, token),
		ReadHeaderTimeout: 10 * time.Second,
	}
	m.mu.Lock()
	m.srv = srv
	m.ln = ln
	m.err = ""
	m.mu.Unlock()
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			m.mu.Lock()
			m.err = err.Error()
			m.mu.Unlock()
		}
	}()
	return nil
}

// Stop closes the LAN listener.
func (m *LANManager) Stop() {
	m.mu.Lock()
	srv := m.srv
	m.srv = nil
	m.ln = nil
	m.mu.Unlock()
	if srv != nil {
		_ = srv.Close()
	}
}

// Err returns the last listener error.
func (m *LANManager) Err() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.err
}

const loginHTML = `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>收藏品管理 · 访问验证</title>
<style>body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;background:#f6f4ef;font-family:"Microsoft YaHei",system-ui,sans-serif;color:#27303f}
.box{background:#fff;border:1px solid #e6e0d4;border-radius:16px;padding:32px;width:min(360px,86vw);box-shadow:0 16px 40px rgba(31,41,55,.08)}
h1{font-size:18px;margin:0 0 6px}p{font-size:13px;color:#7b8494;margin:0 0 20px}
input{width:100%;box-sizing:border-box;padding:12px 14px;border:1px solid #d9d2c4;border-radius:10px;font-size:15px;letter-spacing:2px;outline:none}
input:focus{border-color:#b7791f;box-shadow:0 0 0 3px rgba(183,121,31,.12)}
button{width:100%;margin-top:14px;padding:12px;border:0;border-radius:10px;background:#1f2937;color:#fff;font-size:15px;cursor:pointer}
button:hover{background:#111827}.err{color:#b42318;font-size:13px;margin-top:12px}</style></head>
<body><form class="box" method="post" action="/__login">
<h1>收藏品管理</h1><p>请输入设置页显示的访问码</p>
<input name="code" autocomplete="off" autofocus placeholder="6 位访问码">
<button type="submit">进入</button>%s</form></body></html>`

type lanRequestKey struct{}

func tokenAuth(next http.Handler, token string) http.Handler {
	if token == "" {
		token = "666888"
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/__login" {
			if r.Method == http.MethodPost {
				_ = r.ParseForm()
				if subtle.ConstantTimeCompare([]byte(r.FormValue("code")), []byte(token)) == 1 {
					http.SetCookie(w, &http.Cookie{
						Name: "cm_token", Value: token, Path: "/", MaxAge: 30 * 24 * 3600,
						HttpOnly: true, SameSite: http.SameSiteLaxMode,
					})
					http.Redirect(w, r, "/", http.StatusSeeOther)
					return
				}
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, strings.Replace(loginHTML, "%s", `<div class="err">访问码不正确</div>`, 1))
			return
		}
		if c, err := r.Cookie("cm_token"); err == nil &&
			subtle.ConstantTimeCompare([]byte(c.Value), []byte(token)) == 1 {
			r = r.WithContext(context.WithValue(r.Context(), lanRequestKey{}, true))
			next.ServeHTTP(w, r)
			return
		}
		if q := r.URL.Query().Get("token"); q != "" &&
			subtle.ConstantTimeCompare([]byte(q), []byte(token)) == 1 {
			http.SetCookie(w, &http.Cookie{
				Name: "cm_token", Value: token, Path: "/", MaxAge: 30 * 24 * 3600,
				HttpOnly: true, SameSite: http.SameSiteLaxMode,
			})
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, strings.Replace(loginHTML, "%s", "", 1))
	})
}

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/media/") {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" {
		name = "index.html"
	}
	if _, err := fs.Stat(s.Web, name); err != nil {
		name = "index.html"
	}
	if strings.HasSuffix(name, ".html") {
		w.Header().Set("Cache-Control", "no-cache")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=3600")
	}
	http.ServeFileFS(w, r, s.Web, name)
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				s.Logger.Printf("panic %s %s: %v", r.Method, r.URL.Path, rec)
				writeError(w, http.StatusInternalServerError, "服务器内部错误")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) logger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		if strings.HasPrefix(r.URL.Path, "/api/") && sw.status >= 400 {
			s.Logger.Printf("%s %s -> %d", r.Method, r.URL.Path, sw.status)
		}
	})
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "same-origin")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func readJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("请求数据格式错误: %w", err)
	}
	return nil
}

// copyLimited is a helper for multipart parsing.
func copyLimited(dst io.Writer, src io.Reader, max int64) (int64, error) {
	return io.Copy(dst, io.LimitReader(src, max))
}
