package api

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"collectibles-manager/internal/model"
	"collectibles-manager/internal/service"
	"collectibles-manager/internal/store"
)

func newStatusTestServer(t *testing.T) (*Server, *service.Service) {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	svc := service.New(st, "test")
	return New(svc, nil, "test", log.New(io.Discard, "", 0)), svc
}

func TestTouchItemStatus(t *testing.T) {
	type payment struct {
		kind   string
		amount float64
		status string
	}
	tests := []struct {
		name     string
		payments []payment
		want     string
	}{
		{
			name:     "no payments keeps preorder",
			payments: nil,
			want:     "preorder",
		},
		{
			name:     "deposit paid only",
			payments: []payment{{"deposit", 100, "paid"}},
			want:     "balance_missing",
		},
		{
			name:     "deposit paid with shipping only",
			payments: []payment{{"deposit", 100, "paid"}, {"shipping", 20, "unpaid"}},
			want:     "balance_missing",
		},
		{
			name:     "deposit and unpaid balance",
			payments: []payment{{"deposit", 100, "paid"}, {"balance", 500, "unpaid"}},
			want:     "balance_due",
		},
		{
			name:     "unpaid balance without deposit",
			payments: []payment{{"balance", 500, "unpaid"}},
			want:     "full_due",
		},
		{
			name:     "zero deposit is treated as no deposit",
			payments: []payment{{"deposit", 0, "paid"}, {"balance", 500, "unpaid"}},
			want:     "full_due",
		},
		{
			name:     "unpaid deposit plus unpaid balance",
			payments: []payment{{"deposit", 100, "unpaid"}, {"balance", 500, "unpaid"}},
			want:     "balance_due",
		},
		{
			name:     "deposit and paid balance",
			payments: []payment{{"deposit", 100, "paid"}, {"balance", 500, "paid"}},
			want:     "balance_paid",
		},
		{
			name:     "paid balance without deposit",
			payments: []payment{{"balance", 500, "paid"}},
			want:     "full_paid",
		},
		{
			name:     "partial balance still due",
			payments: []payment{{"balance", 200, "paid"}, {"balance", 300, "unpaid"}},
			want:     "full_due",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv, svc := newStatusTestServer(t)
			item, err := svc.Store.CreateItem(&model.Item{Name: "test", Status: "preorder", OfficialCurrency: "CNY"})
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range tt.payments {
				if _, err := svc.Store.CreatePayment(&model.Payment{
					ItemID: item.ID, Kind: p.kind, Amount: p.amount, Currency: "CNY",
					Status: p.status, RateSnapshot: 1,
				}); err != nil {
					t.Fatal(err)
				}
			}
			srv.touchItemStatus(item.ID)
			got, err := svc.Store.GetItem(item.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != tt.want {
				t.Errorf("status = %q, want %q", got.Status, tt.want)
			}
		})
	}
}

func TestListItemsFilterEndpoint(t *testing.T) {
	srv, svc := newStatusTestServer(t)
	for _, item := range []model.Item{
		{Name: "A", Scale: "1/7", Channel: "官方", Category: "手办", Tags: "限定, 特典", Status: "preorder", OfficialCurrency: "CNY"},
		{Name: "B", Scale: "1/6", Channel: "闲鱼", Category: "雕像", Tags: "限定", Status: "preorder", OfficialCurrency: "CNY"},
	} {
		if _, err := svc.Store.CreateItem(&item); err != nil {
			t.Fatal(err)
		}
	}

	params := url.Values{}
	params.Set("scale", "1/7")
	params.Set("tag", "限定")
	req := httptest.NewRequest(http.MethodGet, "/api/items?"+params.Encode(), nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Items []model.Item `json:"items"`
		Total int          `json:"total"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload.Total != 1 || len(payload.Items) != 1 || payload.Items[0].Name != "A" {
		t.Fatalf("payload = %+v, want only A", payload)
	}

	for _, query := range []string{"priceMin=abc", "priceMin=-1", "dateFrom=2026-13-01"} {
		bad := httptest.NewRequest(http.MethodGet, "/api/items?"+query, nil)
		badRec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(badRec, bad)
		if badRec.Code != http.StatusBadRequest {
			t.Errorf("%s status = %d, want 400", query, badRec.Code)
		}
	}
}

func TestSetPrimaryImageEndpoint(t *testing.T) {
	srv, svc := newStatusTestServer(t)
	item, err := svc.Store.CreateItem(&model.Item{Name: "多图", OfficialCurrency: "CNY"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Store.AddImage(item.ID, "a.png"); err != nil {
		t.Fatal(err)
	}
	b, err := svc.Store.AddImage(item.ID, "b.png")
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPut, "/api/images/"+strconv.FormatInt(b.ID, 10)+"/primary", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	covers, err := svc.Store.CoverMap()
	if err != nil {
		t.Fatal(err)
	}
	if covers[item.ID] != "b.png" {
		t.Errorf("cover = %q, want b.png", covers[item.ID])
	}

	missing := httptest.NewRequest(http.MethodPut, "/api/images/999999/primary", nil)
	missingRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(missingRec, missing)
	if missingRec.Code != http.StatusNotFound {
		t.Errorf("missing image status = %d, want 404", missingRec.Code)
	}
}

func TestReorderEndpoint(t *testing.T) {
	srv, svc := newStatusTestServer(t)
	ids := make([]int64, 0, 3)
	for _, name := range []string{"A", "B", "C"} {
		item, err := svc.Store.CreateItem(&model.Item{Name: name, OfficialCurrency: "CNY"})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, item.ID)
	}
	body := fmt.Sprintf(`{"ids":[%d,%d,%d]}`, ids[2], ids[0], ids[1])
	req := httptest.NewRequest(http.MethodPut, "/api/items/order", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	got, err := svc.Store.ListItems(model.ItemFilter{Sort: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"C", "A", "B"}
	for i := range want {
		if got[i].Name != want[i] {
			t.Fatalf("order = %+v, want %v", got, want)
		}
	}
}

func TestBulkRenameEndpoint(t *testing.T) {
	srv, svc := newStatusTestServer(t)
	if _, err := svc.Store.CreateItem(&model.Item{Name: "A", IP: "F1", Tags: "限定, 特典", OfficialCurrency: "CNY"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Store.CreateItem(&model.Item{Name: "B", IP: "F1", Tags: "限定", OfficialCurrency: "CNY"}); err != nil {
		t.Fatal(err)
	}

	do := func(body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/items/bulk-rename", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		return rec
	}
	rec := do(`{"field":"ip","from":"F1","to":"F1 2026"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var result struct {
		Updated int64 `json:"updated"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if result.Updated != 2 {
		t.Errorf("updated = %d, want 2", result.Updated)
	}
	items, err := svc.Store.ListItems(model.ItemFilter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.IP != "F1 2026" {
			t.Errorf("ip = %q, want F1 2026", item.IP)
		}
	}

	for _, body := range []string{
		`{"field":"unknown","from":"x","to":"y"}`,
		`{"field":"ip","from":"","to":"y"}`,
		`{"field":"tag","from":"限定","to":"a,b"}`,
	} {
		if rec := do(body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s status = %d, want 400", body, rec.Code)
		}
	}
}

func TestPurchaseTypeValidationAndFilter(t *testing.T) {
	srv, svc := newStatusTestServer(t)
	for _, item := range []model.Item{
		{Name: "预售", PurchaseType: "preorder", Status: "preorder", OfficialCurrency: "CNY"},
		{Name: "现货", PurchaseType: "instock", Status: "preorder", OfficialCurrency: "CNY"},
	} {
		if _, err := svc.Store.CreateItem(&item); err != nil {
			t.Fatal(err)
		}
	}

	bad := httptest.NewRequest(http.MethodPost, "/api/items",
		strings.NewReader(`{"name":"无效","purchaseType":"unknown","officialCurrency":"CNY"}`))
	bad.Header.Set("Content-Type", "application/json")
	badRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(badRec, bad)
	if badRec.Code != http.StatusBadRequest {
		t.Errorf("invalid purchase type status = %d, want 400", badRec.Code)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/items?purchaseType=instock", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Items []model.Item `json:"items"`
		Total int          `json:"total"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload.Total != 1 || len(payload.Items) != 1 || payload.Items[0].Name != "现货" {
		t.Fatalf("payload = %+v, want only 现货", payload)
	}
}
