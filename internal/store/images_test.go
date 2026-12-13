package store

import (
	"errors"
	"testing"

	"collectibles-manager/internal/model"
)

func TestPrimaryImageMigration(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	item, err := st.CreateItem(&model.Item{Name: "旧多图", OfficialCurrency: "CNY"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddImage(item.ID, "a.png"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddImage(item.ID, "b.png"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`ALTER TABLE images DROP COLUMN is_primary`); err != nil {
		t.Fatalf("simulate old schema: %v", err)
	}
	if _, err := st.DB.Exec(`PRAGMA user_version = 6`); err != nil {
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
	images, err := st2.ListImages(item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(images) != 2 || !images[0].IsPrimary || images[1].IsPrimary {
		t.Fatalf("migrated primary flags = %+v, want first primary", images)
	}
	covers, err := st2.CoverMap()
	if err != nil {
		t.Fatal(err)
	}
	if covers[item.ID] != "a.png" {
		t.Errorf("migrated cover = %q, want a.png", covers[item.ID])
	}
}

func TestPrimaryImageSelection(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	item, err := st.CreateItem(&model.Item{Name: "多图藏品", OfficialCurrency: "CNY"})
	if err != nil {
		t.Fatal(err)
	}
	a, err := st.AddImage(item.ID, "a.png")
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.AddImage(item.ID, "b.png")
	if err != nil {
		t.Fatal(err)
	}
	c, err := st.AddImage(item.ID, "c.png")
	if err != nil {
		t.Fatal(err)
	}
	if !a.IsPrimary || b.IsPrimary || c.IsPrimary {
		t.Fatalf("initial primary flags = %v/%v/%v, want true/false/false", a.IsPrimary, b.IsPrimary, c.IsPrimary)
	}

	cover := func() string {
		t.Helper()
		covers, err := st.CoverMap()
		if err != nil {
			t.Fatal(err)
		}
		return covers[item.ID]
	}
	if cover() != "a.png" {
		t.Errorf("cover = %q, want a.png", cover())
	}

	if err := st.SetPrimaryImage(b.ID); err != nil {
		t.Fatal(err)
	}
	images, err := st.ListImages(item.ID)
	if err != nil {
		t.Fatal(err)
	}
	flags := map[string]bool{}
	for _, img := range images {
		flags[img.Filename] = img.IsPrimary
	}
	if flags["a.png"] || !flags["b.png"] || flags["c.png"] {
		t.Errorf("flags after set = %v, want only b.png", flags)
	}
	if cover() != "b.png" {
		t.Errorf("cover after set = %q, want b.png", cover())
	}
	full, err := st.GetItem(item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if full.Cover != "b.png" {
		t.Errorf("item cover after set = %q, want b.png", full.Cover)
	}

	if _, err := st.DeleteImage(b.ID); err != nil {
		t.Fatal(err)
	}
	if cover() != "a.png" {
		t.Errorf("cover after deleting primary = %q, want a.png", cover())
	}

	if _, err := st.DeleteImage(a.ID); err != nil {
		t.Fatal(err)
	}
	if cover() != "c.png" {
		t.Errorf("cover after second delete = %q, want c.png", cover())
	}
	if _, err := st.DeleteImage(c.ID); err != nil {
		t.Fatal(err)
	}
	if cover() != "" {
		t.Errorf("cover after deleting all = %q, want empty", cover())
	}

	if err := st.SetPrimaryImage(999999); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing image error = %v, want ErrNotFound", err)
	}
}
