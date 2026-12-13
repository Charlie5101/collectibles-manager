package store

import (
	"testing"

	"collectibles-manager/internal/model"
)

func TestExpandedItemSorts(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	items := []model.Item{
		{Name: "Alpha", Status: "arrived", Category: "手办", Brand: "GSC", IP: "Fate", Scale: "1/7",
			OfficialPrice: 100, OfficialCurrency: "CNY", PreorderDate: "2025-01-01", ReleaseDate: "2025-06-01",
			ActualShipDate: "2025-05-01", ArrivalDate: "2025-07-01"},
		{Name: "bravo", Status: "preorder", Category: "雕像", Brand: "Alter", IP: "Fate", Scale: "1/6",
			OfficialPrice: 300, OfficialCurrency: "CNY", PreorderDate: "2025-03-01"},
		{Name: "Charlie", Status: "balance_due", OfficialPrice: 200, OfficialCurrency: "CNY",
			ReleaseDate: "2025-02-01", ActualShipDate: "2025-04-01", ArrivalDate: "2025-08-01"},
		{Name: "delta", Status: "sold", Category: "模型", Brand: "GSC", IP: "Other", Scale: "1/12",
			OfficialPrice: 50, OfficialCurrency: "CNY", PreorderDate: "2024-12-01", ReleaseDate: "2025-01-01",
			ActualShipDate: "2024-12-20", ArrivalDate: "2025-02-01"},
	}
	for i := range items {
		if _, err := st.CreateItem(&items[i]); err != nil {
			t.Fatal(err)
		}
	}

	names := func(sortKey string) []string {
		t.Helper()
		got, err := st.ListItems(model.ItemFilter{Sort: sortKey})
		if err != nil {
			t.Fatal(err)
		}
		out := make([]string, 0, len(got))
		for _, item := range got {
			out = append(out, item.Name)
		}
		return out
	}
	equal := func(sortKey string, want ...string) {
		t.Helper()
		got := names(sortKey)
		if len(got) != len(want) {
			t.Fatalf("%s = %v, want %v", sortKey, got, want)
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("%s = %v, want %v", sortKey, got, want)
			}
		}
	}

	equal("name", "Alpha", "bravo", "Charlie", "delta")
	equal("name_desc", "delta", "Charlie", "bravo", "Alpha")
	equal("price", "bravo", "Charlie", "Alpha", "delta")
	equal("price_asc", "delta", "Alpha", "Charlie", "bravo")
	equal("status", "bravo", "Charlie", "Alpha", "delta")
	equal("category", "Alpha", "delta", "bravo", "Charlie")
	equal("brand", "bravo", "Alpha", "delta", "Charlie")
	equal("ip", "Alpha", "bravo", "delta", "Charlie")
	equal("scale", "delta", "bravo", "Alpha", "Charlie")
	equal("preorder_desc", "bravo", "Alpha", "delta", "Charlie")
	equal("preorder_asc", "delta", "Alpha", "bravo", "Charlie")
	equal("arrival_desc", "Charlie", "Alpha", "delta", "bravo")
	equal("release_asc", "delta", "Charlie", "Alpha", "bravo")
	equal("actual_ship_desc", "Alpha", "Charlie", "delta", "bravo")
	equal("manual", "Alpha", "bravo", "Charlie", "delta")
}

func TestManualSortMigration(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	a, err := st.CreateItem(&model.Item{Name: "A", OfficialCurrency: "CNY"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.CreateItem(&model.Item{Name: "B", OfficialCurrency: "CNY"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`ALTER TABLE items DROP COLUMN sort_order`); err != nil {
		t.Fatalf("simulate old schema: %v", err)
	}
	if _, err := st.DB.Exec(`PRAGMA user_version = 7`); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	st2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	got, err := st2.ListItems(model.ItemFilter{Sort: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != b.ID || got[1].ID != a.ID {
		t.Fatalf("migrated order = %+v, want B then A", got)
	}
	c, err := st2.CreateItem(&model.Item{Name: "C", OfficialCurrency: "CNY"})
	if err != nil {
		t.Fatal(err)
	}
	got, err = st2.ListItems(model.ItemFilter{Sort: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[2].ID != c.ID {
		t.Fatalf("new item not appended after migration: %+v", got)
	}
}

func TestManualReorder(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	created := make([]*model.Item, 0, 3)
	for _, name := range []string{"A", "B", "C"} {
		item, err := st.CreateItem(&model.Item{Name: name, OfficialCurrency: "CNY"})
		if err != nil {
			t.Fatal(err)
		}
		created = append(created, item)
	}
	ids := []int64{created[2].ID, created[0].ID, created[1].ID}
	if err := st.ReorderItems(ids); err != nil {
		t.Fatal(err)
	}
	got, err := st.ListItems(model.ItemFilter{Sort: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("manual order length = %d, want 3", len(got))
	}
	want := []string{"C", "A", "B"}
	for i, item := range got {
		if item.Name != want[i] {
			t.Fatalf("manual order = %v, want %v", []string{got[0].Name, got[1].Name, got[2].Name}, want)
		}
	}

	appended, err := st.CreateItem(&model.Item{Name: "D", OfficialCurrency: "CNY"})
	if err != nil {
		t.Fatal(err)
	}
	got, err = st.ListItems(model.ItemFilter{Sort: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 || got[3].ID != appended.ID {
		t.Fatalf("new item should be appended, got %+v", got)
	}

	if err := st.ReorderItems([]int64{created[2].ID, created[1].ID}); err == nil {
		t.Fatal("partial reorder should fail")
	}
	if err := st.ReorderItems([]int64{created[0].ID, created[0].ID, created[1].ID, created[2].ID}); err == nil {
		t.Fatal("duplicate reorder should fail")
	}
}
