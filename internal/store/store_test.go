package store

import (
	"testing"

	"collectibles-manager/internal/model"
)

func TestScreenshotModeDefaultAndMigration(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := st.GetSetting("screenshot_mode", ""); got != "custom" {
		t.Fatalf("fresh screenshot mode = %q, want custom", got)
	}
	if err := st.SetSetting("screenshot_mode", "system"); err != nil {
		t.Fatal(err)
	}
	// Pretend the database is from 1.2.1, where system was the default.
	if _, err := st.DB.Exec("PRAGMA user_version = 2"); err != nil {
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
	if got := st2.GetSetting("screenshot_mode", ""); got != "custom" {
		t.Fatalf("migrated screenshot mode = %q, want custom", got)
	}
}

// TestFullPaymentStatusMigration simulates a 1.0.1 database (user_version=1)
// and checks that balance-only rows are normalised on the next start.
func TestFullPaymentStatusMigration(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}

	due, err := st.CreateItem(&model.Item{Name: "无定金待付", Status: "balance_due", OfficialCurrency: "CNY"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreatePayment(&model.Payment{ItemID: due.ID, Kind: "balance", Amount: 500, Currency: "CNY", Status: "unpaid", RateSnapshot: 1}); err != nil {
		t.Fatal(err)
	}

	paid, err := st.CreateItem(&model.Item{Name: "无定金已付", Status: "balance_paid", OfficialCurrency: "CNY"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreatePayment(&model.Payment{ItemID: paid.ID, Kind: "balance", Amount: 600, Currency: "CNY", Status: "paid", RateSnapshot: 1}); err != nil {
		t.Fatal(err)
	}

	withDeposit, err := st.CreateItem(&model.Item{Name: "有定金", Status: "balance_due", OfficialCurrency: "CNY"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreatePayment(&model.Payment{ItemID: withDeposit.ID, Kind: "deposit", Amount: 100, Currency: "CNY", Status: "paid", RateSnapshot: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreatePayment(&model.Payment{ItemID: withDeposit.ID, Kind: "balance", Amount: 400, Currency: "CNY", Status: "unpaid", RateSnapshot: 1}); err != nil {
		t.Fatal(err)
	}

	// Pretend this database was created by 1.0.1.
	if _, err := st.DB.Exec("PRAGMA user_version = 1"); err != nil {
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

	cases := []struct {
		id   int64
		want string
	}{
		{due.ID, "full_due"},
		{paid.ID, "full_paid"},
		{withDeposit.ID, "balance_due"},
	}
	for _, c := range cases {
		item, err := st2.GetItem(c.id)
		if err != nil {
			t.Fatal(err)
		}
		if item.Status != c.want {
			t.Errorf("item %d status = %q, want %q", c.id, item.Status, c.want)
		}
	}
}

func TestPurchaseTypeMigration(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`ALTER TABLE items DROP COLUMN purchase_type`); err != nil {
		t.Fatalf("simulate old schema: %v", err)
	}
	if _, err := st.DB.Exec(`PRAGMA user_version = 5`); err != nil {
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
	item, err := st2.CreateItem(&model.Item{Name: "旧库新藏品", OfficialCurrency: "CNY"})
	if err != nil {
		t.Fatal(err)
	}
	if item.PurchaseType != "preorder" {
		t.Errorf("migrated purchase type = %q, want preorder", item.PurchaseType)
	}
}

func TestDepositPaidStatusMigration(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	item, err := st.CreateItem(&model.Item{Name: "定金已付", Status: "deposit_paid", OfficialCurrency: "CNY"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreatePayment(&model.Payment{ItemID: item.ID, Kind: "deposit", Amount: 100, Currency: "CNY", Status: "paid", RateSnapshot: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec("PRAGMA user_version = 3"); err != nil {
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
	got, err := st2.GetItem(item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "balance_missing" {
		t.Fatalf("status = %q, want balance_missing", got.Status)
	}
}
