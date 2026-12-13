package store

import (
	"testing"

	"collectibles-manager/internal/model"
)

func TestBulkRenameFields(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	items := []model.Item{
		{Name: "A", IP: "F1", Brand: "GSC", Category: "手办", Channel: "官方", Tags: "限定, 特典", OfficialCurrency: "CNY"},
		{Name: "B", IP: "F1", Brand: "Alter", Category: "模型", Channel: "闲鱼", Tags: "限定，现货", OfficialCurrency: "CNY"},
		{Name: "C", IP: "F2", Brand: "GSC", Category: "手办", Channel: "官方", Tags: "特典", OfficialCurrency: "CNY"},
	}
	for i := range items {
		if _, err := st.CreateItem(&items[i]); err != nil {
			t.Fatal(err)
		}
	}
	reload := func() map[string]model.Item {
		t.Helper()
		got, err := st.ListItems(model.ItemFilter{})
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]model.Item{}
		for _, item := range got {
			out[item.Name] = item
		}
		return out
	}

	updated, err := st.BulkRename("ip", "F1", "F1 2026")
	if err != nil {
		t.Fatal(err)
	}
	if updated != 2 {
		t.Errorf("ip updated = %d, want 2", updated)
	}
	got := reload()
	if got["A"].IP != "F1 2026" || got["B"].IP != "F1 2026" || got["C"].IP != "F2" {
		t.Errorf("ip rename result = %v", got)
	}

	updated, err = st.BulkRename("brand", "GSC", "Good Smile")
	if err != nil {
		t.Fatal(err)
	}
	if updated != 2 {
		t.Errorf("brand updated = %d, want 2", updated)
	}
	got = reload()
	if got["A"].Brand != "Good Smile" || got["C"].Brand != "Good Smile" {
		t.Errorf("brand rename result = %v", got)
	}

	updated, err = st.BulkRename("category", "手办", "")
	if err != nil {
		t.Fatal(err)
	}
	if updated != 2 {
		t.Errorf("category updated = %d, want 2", updated)
	}
	got = reload()
	if got["A"].Category != "" || got["C"].Category != "" {
		t.Errorf("category clear result = %v", got)
	}

	updated, err = st.BulkRename("channel", "官方", "官方商城")
	if err != nil {
		t.Fatal(err)
	}
	if updated != 2 {
		t.Errorf("channel updated = %d, want 2", updated)
	}
	got = reload()
	if got["A"].Channel != "官方商城" || got["C"].Channel != "官方商城" {
		t.Errorf("channel rename result = %v", got)
	}
}

func TestBulkRenameTags(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	items := []model.Item{
		{Name: "A", Tags: "限定, 特典", OfficialCurrency: "CNY"},
		{Name: "B", Tags: "限定，现货", OfficialCurrency: "CNY"},
		{Name: "C", Tags: "特典", OfficialCurrency: "CNY"},
		{Name: "D", Tags: "限定, 特典", OfficialCurrency: "CNY"},
	}
	for i := range items {
		if _, err := st.CreateItem(&items[i]); err != nil {
			t.Fatal(err)
		}
	}
	reload := func() map[string]string {
		t.Helper()
		got, err := st.ListItems(model.ItemFilter{})
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, item := range got {
			out[item.Name] = item.Tags
		}
		return out
	}

	updated, err := st.BulkRename("tag", "限定", "会场限定")
	if err != nil {
		t.Fatal(err)
	}
	if updated != 3 {
		t.Errorf("tag updated = %d, want 3", updated)
	}
	got := reload()
	if got["A"] != "会场限定, 特典" || got["B"] != "会场限定, 现货" || got["D"] != "会场限定, 特典" {
		t.Errorf("tag rename result = %v", got)
	}

	// Replacing with an existing tag deduplicates instead of creating duplicates.
	updated, err = st.BulkRename("tag", "会场限定", "特典")
	if err != nil {
		t.Fatal(err)
	}
	if updated != 3 {
		t.Errorf("tag merge updated = %d, want 3", updated)
	}
	got = reload()
	if got["A"] != "特典" || got["D"] != "特典" || got["B"] != "特典, 现货" {
		t.Errorf("tag merge result = %v", got)
	}

	updated, err = st.BulkRename("tag", "特典", "")
	if err != nil {
		t.Fatal(err)
	}
	if updated != 4 {
		t.Errorf("tag clear updated = %d, want 4", updated)
	}
	got = reload()
	if got["A"] != "" || got["C"] != "" || got["D"] != "" || got["B"] != "现货" {
		t.Errorf("tag clear result = %v", got)
	}
}
