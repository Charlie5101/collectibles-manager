package api

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"collectibles-manager/internal/model"
	"collectibles-manager/internal/store"
)

func (s *Server) handleScreenshot(w http.ResponseWriter, r *http.Request) {
	if lan, _ := r.Context().Value(lanRequestKey{}).(bool); lan {
		writeError(w, http.StatusForbidden, "截图功能仅限本机使用")
		return
	}
	itemID, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := s.Svc.Store.GetItem(itemID); err == store.ErrNotFound {
		writeError(w, http.StatusNotFound, "收藏品不存在")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	mode := s.Svc.Store.GetSetting("screenshot_mode", "custom")
	timeout := 30 * time.Second
	if mode == "custom" {
		timeout = 120 * time.Second
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()

	// Give the Wails window time to minimise. Doing this in Go avoids the
	// background-timer throttling of a minimised WebView2 page.
	select {
	case <-time.After(200 * time.Millisecond):
	case <-ctx.Done():
		writeError(w, http.StatusRequestTimeout, "截图已取消")
		return
	}

	data, err := s.Capture(ctx, mode)
	if err != nil {
		status := http.StatusBadGateway
		if ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) {
			status = http.StatusRequestTimeout
		}
		writeError(w, status, "截图失败："+err.Error())
		return
	}
	if len(data) < 8 || len(data) > maxImageBytes {
		writeError(w, http.StatusBadRequest, "截图数据大小异常")
		return
	}
	if !bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		writeError(w, http.StatusBadRequest, "截图不是有效的 PNG 图片")
		return
	}

	name := store.RandomName() + ".png"
	path := filepath.Join(s.Svc.Store.ImagesDir(), name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	img, err := s.Svc.Store.AddImage(itemID, name)
	if err != nil {
		_ = os.Remove(path)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"images": []model.Image{*img}})
}
