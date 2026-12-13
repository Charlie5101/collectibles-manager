package api

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"collectibles-manager/internal/model"
)

func tinyPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestScreenshotEndpoint(t *testing.T) {
	srv, svc := newStatusTestServer(t)
	item, err := svc.Store.CreateItem(&model.Item{Name: "shot", OfficialCurrency: "CNY"})
	if err != nil {
		t.Fatal(err)
	}
	pngData := tinyPNG(t)
	calls := 0
	srv.Capture = func(ctx context.Context, mode string) ([]byte, error) {
		calls++
		if mode != "custom" {
			t.Errorf("mode = %q, want custom", mode)
		}
		return pngData, nil
	}

	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/items/%d/screenshot", item.ID), nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if calls != 1 {
		t.Fatalf("capture calls = %d, want 1", calls)
	}
	got, err := svc.Store.GetItem(item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Images) != 1 {
		t.Fatalf("images = %d, want 1", len(got.Images))
	}
	if _, err := os.Stat(filepath.Join(svc.Store.ImagesDir(), got.Images[0].Filename)); err != nil {
		t.Fatalf("saved image missing: %v", err)
	}
}

func TestScreenshotRejectsLAN(t *testing.T) {
	srv, svc := newStatusTestServer(t)
	item, err := svc.Store.CreateItem(&model.Item{Name: "shot", OfficialCurrency: "CNY"})
	if err != nil {
		t.Fatal(err)
	}
	srv.Capture = func(ctx context.Context, mode string) ([]byte, error) {
		t.Fatal("capture must not be called from LAN")
		return nil, nil
	}

	ctx := context.WithValue(context.Background(), lanRequestKey{}, true)
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/items/%d/screenshot", item.ID), nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}

func TestScreenshotRejectsBadData(t *testing.T) {
	srv, svc := newStatusTestServer(t)
	item, err := svc.Store.CreateItem(&model.Item{Name: "shot", OfficialCurrency: "CNY"})
	if err != nil {
		t.Fatal(err)
	}
	srv.Capture = func(ctx context.Context, mode string) ([]byte, error) {
		return []byte("not a png"), nil
	}

	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/items/%d/screenshot", item.ID), nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestScreenshotSystemMode(t *testing.T) {
	srv, svc := newStatusTestServer(t)
	if err := svc.Store.SetSetting("screenshot_mode", "system"); err != nil {
		t.Fatal(err)
	}
	item, err := svc.Store.CreateItem(&model.Item{Name: "shot", OfficialCurrency: "CNY"})
	if err != nil {
		t.Fatal(err)
	}
	pngData := tinyPNG(t)
	srv.Capture = func(ctx context.Context, mode string) ([]byte, error) {
		if mode != "system" {
			t.Errorf("mode = %q, want system", mode)
		}
		return pngData, nil
	}

	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/items/%d/screenshot", item.ID), nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
}
