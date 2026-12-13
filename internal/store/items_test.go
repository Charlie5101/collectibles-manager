package store

import (
	"sort"
	"testing"

	"collectibles-manager/internal/model"
)

func TestListItemsExtraFilters(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	items := []model.Item{
		{
			Name: "A", Category: "手办", Scale: "1/7", Channel: "官方",
			Tags: "限定, 特典", OfficialCurrency: "CNY",
			PreorderDate: "2025-06-01", ReleaseDate: "2025-12-01",
			ActualShipDate: "2025-11-20", ArrivalDate: "2026-01-10",
		},
		{
			Name: "B", Category: "雕像", Scale: "1/6", Channel: "闲鱼",
			Tags: "限定", OfficialCurrency: "CNY",
			PreorderDate: "2025-07-01", ReleaseDate: "2026-01-01",
			ActualShipDate: "2026-01-20", ArrivalDate: "2026-02-15",
		},
		{
			Name: "C", Category: "手办", Scale: "1/7", Channel: "官方",
			Tags: "现货，特典", OfficialCurrency: "CNY",
			PreorderDate: "2025-08-01", ReleaseDate: "2026-02-01",
			ActualShipDate: "2026-02-20", ArrivalDate: "2026-03-20",
		},
	}
	for i := range items {
		if _, err := st.CreateItem(&items[i]); err != nil {
			t.Fatal(err)
		}
	}

	names := func(filter model.ItemFilter) []string {
		t.Helper()
		got, err := st.ListItems(filter)
		if err != nil {
			t.Fatal(err)
		}
		out := make([]string, 0, len(got))
		for _, item := range got {
			out = append(out, item.Name)
		}
		sort.Strings(out)
		return out
	}
	equal := func(got []string, want ...string) {
		t.Helper()
		sort.Strings(want)
		if len(got) != len(want) {
			t.Fatalf("got %v, want %v", got, want)
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("got %v, want %v", got, want)
			}
		}
	}

	equal(names(model.ItemFilter{Scale: "1/7"}), "A", "C")
	equal(names(model.ItemFilter{Channel: "官方"}), "A", "C")
	equal(names(model.ItemFilter{Tag: "限定"}), "A", "B")
	equal(names(model.ItemFilter{Tag: "特典"}), "A", "C")
	equal(names(model.ItemFilter{Tag: "现货"}), "C")
	equal(names(model.ItemFilter{Category: "手办", Scale: "1/7", Channel: "官方"}), "A", "C")
	equal(names(model.ItemFilter{DateField: "arrival", DateFrom: "2026-02-01", DateTo: "2026-03-01"}), "B")
	equal(names(model.ItemFilter{DateField: "actualShip", DateTo: "2026-01-31"}), "A", "B")
	equal(names(model.ItemFilter{DateField: "preorder", DateFrom: "2025-07-01", DateTo: "2025-08-01"}), "B", "C")
	equal(names(model.ItemFilter{DateField: "created", DateFrom: "2000-01-01"}), "A", "B", "C")

	facets, err := st.Facets()
	if err != nil {
		t.Fatal(err)
	}
	contains := func(list []string, value string) bool {
		for _, v := range list {
			if v == value {
				return true
			}
		}
		return false
	}
	for _, value := range []string{"1/7", "1/6"} {
		if !contains(facets.Scales, value) {
			t.Errorf("scales missing %q: %v", value, facets.Scales)
		}
	}
	for _, value := range []string{"官方", "闲鱼"} {
		if !contains(facets.Channels, value) {
			t.Errorf("channels missing %q: %v", value, facets.Channels)
		}
	}
	for _, value := range []string{"限定", "特典", "现货"} {
		if !contains(facets.Tags, value) {
			t.Errorf("tags missing %q: %v", value, facets.Tags)
		}
	}
}

func TestPurchaseTypeDefaultAndFilter(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	defaulted, err := st.CreateItem(&model.Item{Name: "默认预售", OfficialCurrency: "CNY"})
	if err != nil {
		t.Fatal(err)
	}
	if defaulted.PurchaseType != "preorder" {
		t.Errorf("default purchase type = %q, want preorder", defaulted.PurchaseType)
	}

	instock, err := st.CreateItem(&model.Item{Name: "现货", OfficialCurrency: "CNY", PurchaseType: "instock"})
	if err != nil {
		t.Fatal(err)
	}
	if instock.PurchaseType != "instock" {
		t.Errorf("stored purchase type = %q, want instock", instock.PurchaseType)
	}

	items, err := st.ListItems(model.ItemFilter{PurchaseType: "instock"})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ID != instock.ID {
		t.Fatalf("instock filter = %+v, want only instock", items)
	}

	preorder, err := st.ListItems(model.ItemFilter{PurchaseType: "preorder"})
	if err != nil {
		t.Fatal(err)
	}
	if len(preorder) != 1 || preorder[0].ID != defaulted.ID {
		t.Fatalf("preorder filter = %+v, want only defaulted", preorder)
	}
}
