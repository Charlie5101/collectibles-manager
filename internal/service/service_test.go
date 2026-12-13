package service

import (
	"sort"
	"testing"
	"time"

	"collectibles-manager/internal/model"
	"collectibles-manager/internal/store"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return New(st, "test")
}

func mustItem(t *testing.T, s *Service, item model.Item) *model.Item {
	t.Helper()
	created, err := s.Store.CreateItem(&item)
	if err != nil {
		t.Fatalf("create item: %v", err)
	}
	return created
}

func mustPayment(t *testing.T, s *Service, p model.Payment) *model.Payment {
	t.Helper()
	created, err := s.Store.CreatePayment(&p)
	if err != nil {
		t.Fatalf("create payment: %v", err)
	}
	return created
}

func TestMoneyAndStats(t *testing.T) {
	s := newTestService(t)

	item := mustItem(t, s, model.Item{
		Name: "Saber", Brand: "GSC", IP: "Fate", Category: "手办",
		OfficialPrice: 10000, OfficialCurrency: "JPY", Status: "preorder",
	})
	mustPayment(t, s, model.Payment{ItemID: item.ID, Kind: "deposit", Amount: 200, Currency: "CNY", Status: "paid", RateSnapshot: 1})
	today := time.Now()
	dueThisMonth := time.Date(today.Year(), today.Month(), minInt(today.Day()+3, 28), 0, 0, 0, 0, today.Location())
	mustPayment(t, s, model.Payment{ItemID: item.ID, Kind: "balance", Amount: 500, Currency: "CNY", Status: "unpaid", RateSnapshot: 1, DueDate: dueThisMonth.Format("2006-01-02")})
	mustPayment(t, s, model.Payment{ItemID: item.ID, Kind: "shipping", Amount: 80, Currency: "CNY", Status: "unpaid", RateSnapshot: 1, DueDate: today.AddDate(0, 2, 0).Format("2006-01-02")})

	cancelled := mustItem(t, s, model.Item{Name: "Cancelled", Status: "cancelled", OfficialCurrency: "CNY"})
	mustPayment(t, s, model.Payment{ItemID: cancelled.ID, Kind: "balance", Amount: 999, Currency: "CNY", Status: "unpaid", RateSnapshot: 1, DueDate: "2020-01-01"})

	got, err := s.GetItem(item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Money.Paid != 200 {
		t.Errorf("paid = %v, want 200", got.Money.Paid)
	}
	if got.Money.Unpaid != 580 {
		t.Errorf("unpaid = %v, want 580", got.Money.Unpaid)
	}
	if got.Money.OutstandingBalance != 500 {
		t.Errorf("balance = %v, want 500", got.Money.OutstandingBalance)
	}
	if got.Money.UnpaidCount != 2 {
		t.Errorf("unpaid count = %v, want 2", got.Money.UnpaidCount)
	}

	stats, err := s.Stats()
	if err != nil {
		t.Fatal(err)
	}
	if stats.Totals.Outstanding != 580 {
		t.Errorf("outstanding = %v, want 580 (cancelled must be excluded)", stats.Totals.Outstanding)
	}
	if stats.Totals.OutstandingBalance != 500 {
		t.Errorf("outstanding balance = %v, want 500", stats.Totals.OutstandingBalance)
	}
	if stats.Totals.ItemCount != 1 {
		t.Errorf("item count = %v, want 1", stats.Totals.ItemCount)
	}
	if len(stats.ByBrand) == 0 || stats.ByBrand[0].Key != "GSC" {
		t.Errorf("brand grouping wrong: %+v", stats.ByBrand)
	}
}

func TestRateModes(t *testing.T) {
	s := newTestService(t)
	item := mustItem(t, s, model.Item{Name: "JP", OfficialPrice: 10000, OfficialCurrency: "JPY", Status: "preorder"})
	mustPayment(t, s, model.Payment{
		ItemID: item.ID, Kind: "balance", Amount: 1000, Currency: "JPY",
		RateSnapshot: 0.04, Status: "unpaid", DueDate: "2030-01-01",
	})
	if err := s.Store.UpsertCurrency(&model.Currency{Code: "JPY", Name: "日元", RateToCNY: 0.05}); err != nil {
		t.Fatal(err)
	}

	_ = s.Store.SetSetting("rate_mode", "current")
	got, _ := s.GetItem(item.ID)
	if got.Money.Unpaid != 50 {
		t.Errorf("current rate unpaid = %v, want 50", got.Money.Unpaid)
	}
	if got.Money.OfficialCNY != 500 {
		t.Errorf("official cny = %v, want 500", got.Money.OfficialCNY)
	}

	_ = s.Store.SetSetting("rate_mode", "snapshot")
	got, _ = s.GetItem(item.ID)
	if got.Money.Unpaid != 40 {
		t.Errorf("snapshot rate unpaid = %v, want 40", got.Money.Unpaid)
	}
}

func TestDeleteCascades(t *testing.T) {
	s := newTestService(t)
	item := mustItem(t, s, model.Item{Name: "X", OfficialCurrency: "CNY"})
	mustPayment(t, s, model.Payment{ItemID: item.ID, Kind: "balance", Amount: 10, Currency: "CNY"})
	if _, err := s.Store.AddImage(item.ID, "x.png"); err != nil {
		t.Fatal(err)
	}
	if err := s.Store.DeleteItem(item.ID); err != nil {
		t.Fatal(err)
	}
	pays, _ := s.Store.AllPayments()
	if len(pays) != 0 {
		t.Errorf("payments not cascaded: %+v", pays)
	}
	var images int
	_ = s.Store.DB.QueryRow("SELECT COUNT(*) FROM images").Scan(&images)
	if images != 0 {
		t.Errorf("images not cascaded: %d", images)
	}
}

func TestBaseCurrencyProtection(t *testing.T) {
	s := newTestService(t)
	if err := s.Store.DeleteCurrency("CNY"); err == nil {
		t.Error("expected error deleting base currency")
	}
	if err := s.Store.UpsertCurrency(&model.Currency{Code: "CNY", Name: "人民币", RateToCNY: 5}); err != nil {
		t.Fatal(err)
	}
	cn, _ := s.Store.GetCurrency("CNY")
	if cn.RateToCNY != 1 {
		t.Errorf("CNY rate = %v, want 1", cn.RateToCNY)
	}
}

func TestCannotDeleteCurrencyInUse(t *testing.T) {
	s := newTestService(t)
	item := mustItem(t, s, model.Item{Name: "X", OfficialCurrency: "JPY", Status: "preorder"})
	mustPayment(t, s, model.Payment{ItemID: item.ID, Kind: "balance", Amount: 100, Currency: "JPY"})
	if err := s.Store.DeleteCurrency("JPY"); err == nil {
		t.Fatal("expected error deleting a currency in use")
	}
	if _, err := s.Store.GetCurrency("JPY"); err != nil {
		t.Fatalf("JPY should still exist: %v", err)
	}
	// Removing the references allows deletion.
	if err := s.Store.DeleteItem(item.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Store.DeleteCurrency("JPY"); err != nil {
		t.Fatalf("delete unused currency: %v", err)
	}
}

func TestNonBaseCurrencyCannotBecomeBase(t *testing.T) {
	s := newTestService(t)
	if err := s.Store.UpsertCurrency(&model.Currency{Code: "JPY", Name: "日元", RateToCNY: 0.05, IsBase: true}); err != nil {
		t.Fatal(err)
	}
	jp, _ := s.Store.GetCurrency("JPY")
	if jp.IsBase {
		t.Error("JPY must not become base")
	}
}

func TestUnrecordedCount(t *testing.T) {
	s := newTestService(t)
	mustItem(t, s, model.Item{Name: "未记录款项", Status: "balance_due", OfficialCurrency: "CNY"})
	mustItem(t, s, model.Item{Name: "已到货无款项", Status: "arrived", OfficialCurrency: "CNY"})
	paid := mustItem(t, s, model.Item{Name: "有款项", Status: "balance_paid", OfficialCurrency: "CNY"})
	mustPayment(t, s, model.Payment{ItemID: paid.ID, Kind: "balance", Amount: 10, Currency: "CNY", Status: "paid", RateSnapshot: 1})

	stats, err := s.Stats()
	if err != nil {
		t.Fatal(err)
	}
	if stats.Totals.UnrecordedCount != 1 {
		t.Errorf("unrecorded count = %d, want 1", stats.Totals.UnrecordedCount)
	}
	if stats.Totals.ItemCount != 3 {
		t.Errorf("item count = %d, want 3", stats.Totals.ItemCount)
	}
}

func TestBalanceMissingStats(t *testing.T) {
	s := newTestService(t)
	item := mustItem(t, s, model.Item{Name: "只付定金", Status: "balance_missing", OfficialCurrency: "CNY"})
	mustPayment(t, s, model.Payment{ItemID: item.ID, Kind: "deposit", Amount: 100, Currency: "CNY", Status: "paid", RateSnapshot: 1})

	stats, err := s.Stats()
	if err != nil {
		t.Fatal(err)
	}
	if stats.Totals.BalanceMissingCount != 1 {
		t.Errorf("balance missing count = %d, want 1", stats.Totals.BalanceMissingCount)
	}
	if len(stats.Missing) != 1 {
		t.Fatalf("missing items = %d, want 1", len(stats.Missing))
	}
	if stats.Missing[0].Paid != 100 {
		t.Errorf("missing paid = %v, want 100", stats.Missing[0].Paid)
	}
	if stats.Totals.Outstanding != 0 {
		t.Errorf("outstanding = %v, want 0", stats.Totals.Outstanding)
	}
	if stats.Totals.UnpaidItemCount != 0 {
		t.Errorf("unpaid item count = %d, want 0", stats.Totals.UnpaidItemCount)
	}
}

func TestBalanceDelayRules(t *testing.T) {
	s := newTestService(t)
	now := time.Now()
	day := func(offset int) string {
		return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).
			AddDate(0, 0, offset).Format("2006-01-02")
	}

	// No actual shipping date: past due balance is delayed, never overdue.
	noShip := mustItem(t, s, model.Item{Name: "未出货", Status: "balance_due", OfficialCurrency: "CNY"})
	mustPayment(t, s, model.Payment{ItemID: noShip.ID, Kind: "balance", Amount: 500, Currency: "CNY", Status: "unpaid", RateSnapshot: 1, DueDate: day(-20)})

	// Shipped 3 days ago: the 7-day grace has not elapsed yet.
	grace := mustItem(t, s, model.Item{Name: "宽限期", Status: "balance_due", OfficialCurrency: "CNY", ActualShipDate: day(-3)})
	mustPayment(t, s, model.Payment{ItemID: grace.ID, Kind: "balance", Amount: 800, Currency: "CNY", Status: "unpaid", RateSnapshot: 1, DueDate: day(-20)})

	// Shipped 10 days ago: grace elapsed, truly overdue.
	late := mustItem(t, s, model.Item{Name: "已超期", Status: "balance_due", OfficialCurrency: "CNY", ActualShipDate: day(-10)})
	mustPayment(t, s, model.Payment{ItemID: late.ID, Kind: "balance", Amount: 300, Currency: "CNY", Status: "unpaid", RateSnapshot: 1, DueDate: day(-20)})

	// Original due date is later than shipping + 7: keep the later date.
	laterDue := mustItem(t, s, model.Item{Name: "原日期更晚", Status: "balance_due", OfficialCurrency: "CNY", ActualShipDate: day(-3)})
	mustPayment(t, s, model.Payment{ItemID: laterDue.ID, Kind: "balance", Amount: 200, Currency: "CNY", Status: "unpaid", RateSnapshot: 1, DueDate: day(20)})

	// Shipping fees keep their own due date.
	shipping := mustItem(t, s, model.Item{Name: "运费", Status: "shipping", OfficialCurrency: "CNY"})
	mustPayment(t, s, model.Payment{ItemID: shipping.ID, Kind: "shipping", Amount: 80, Currency: "CNY", Status: "unpaid", RateSnapshot: 1, DueDate: day(-10)})

	a, err := s.GetItem(noShip.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !a.Money.Delayed || !a.Money.DateMissing || a.Money.Overdue {
		t.Fatalf("no ship money = %+v, want delayed/dateMissing and not overdue", a.Money)
	}
	if a.Money.DelayedAmount != 500 {
		t.Errorf("no ship delayed amount = %v, want 500", a.Money.DelayedAmount)
	}

	b, err := s.GetItem(grace.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !b.Money.Delayed || b.Money.DateMissing || b.Money.Overdue {
		t.Fatalf("grace money = %+v, want delayed and not overdue", b.Money)
	}
	if b.Money.NextDue != day(4) {
		t.Errorf("grace next due = %q, want %q", b.Money.NextDue, day(4))
	}

	c, err := s.GetItem(late.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !c.Money.Overdue || c.Money.Delayed {
		t.Fatalf("late money = %+v, want overdue and not delayed", c.Money)
	}

	d, err := s.GetItem(laterDue.ID)
	if err != nil {
		t.Fatal(err)
	}
	if d.Money.NextDue != day(20) {
		t.Errorf("later due next = %q, want %q", d.Money.NextDue, day(20))
	}

	e, err := s.GetItem(shipping.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !e.Money.Overdue {
		t.Fatalf("shipping money = %+v, want overdue", e.Money)
	}

	stats, err := s.Stats()
	if err != nil {
		t.Fatal(err)
	}
	if stats.Totals.Delayed != 1300 {
		t.Errorf("delayed total = %v, want 1300", stats.Totals.Delayed)
	}
	if stats.Totals.DelayedUndated != 500 {
		t.Errorf("delayed undated = %v, want 500", stats.Totals.DelayedUndated)
	}
	if stats.Totals.DelayedCount != 2 {
		t.Errorf("delayed count = %d, want 2", stats.Totals.DelayedCount)
	}
	if stats.Totals.Overdue != 380 {
		t.Errorf("overdue total = %v, want 380", stats.Totals.Overdue)
	}
	if stats.Totals.OverdueCount != 2 {
		t.Errorf("overdue count = %d, want 2", stats.Totals.OverdueCount)
	}
	if len(stats.Delayed) != 2 {
		t.Fatalf("delayed rows = %d, want 2", len(stats.Delayed))
	}
	for _, row := range stats.Delayed {
		if row.ItemID == noShip.ID && !row.DateMissing {
			t.Errorf("no ship row should be dateMissing")
		}
		if row.ItemID == grace.ID {
			if row.DueDate != day(4) {
				t.Errorf("grace effective due = %q, want %q", row.DueDate, day(4))
			}
			if row.OriginalDue != day(-20) {
				t.Errorf("grace original due = %q, want %q", row.OriginalDue, day(-20))
			}
		}
	}
	foundMonth := false
	for _, m := range stats.Months {
		if m.Month == day(4)[:7] {
			foundMonth = true
		}
	}
	if !foundMonth {
		t.Errorf("grace effective month missing from %+v", stats.Months)
	}
}

func TestListItemsPriceFilterUsesCNY(t *testing.T) {
	s := newTestService(t)
	if err := s.Store.UpsertCurrency(&model.Currency{Code: "USD", Name: "美元", Symbol: "$", RateToCNY: 7}); err != nil {
		t.Fatal(err)
	}
	mustItem(t, s, model.Item{Name: "CNY 100", OfficialPrice: 100, OfficialCurrency: "CNY", Status: "preorder"})
	mustItem(t, s, model.Item{Name: "USD 20", OfficialPrice: 20, OfficialCurrency: "USD", Status: "preorder"})
	mustItem(t, s, model.Item{Name: "USD 200", OfficialPrice: 200, OfficialCurrency: "USD", Status: "preorder"})

	names := func(filter model.ItemFilter) []string {
		t.Helper()
		items, err := s.ListItems(filter)
		if err != nil {
			t.Fatal(err)
		}
		out := make([]string, 0, len(items))
		for _, item := range items {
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

	equal(names(model.ItemFilter{PriceMin: 101, PriceMax: 200}), "USD 20")
	equal(names(model.ItemFilter{PriceMin: 200, PriceMax: 101}), "USD 20")
	equal(names(model.ItemFilter{PriceMin: 101}), "USD 20", "USD 200")
	equal(names(model.ItemFilter{PriceMax: 100}), "CNY 100")
}

func TestInStockSkipsShippingDelay(t *testing.T) {
	s := newTestService(t)
	now := time.Now()
	day := func(offset int) string {
		return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).
			AddDate(0, 0, offset).Format("2006-01-02")
	}

	preorder := mustItem(t, s, model.Item{Name: "预售", Status: "balance_due", OfficialCurrency: "CNY"})
	mustPayment(t, s, model.Payment{ItemID: preorder.ID, Kind: "balance", Amount: 500, Currency: "CNY", Status: "unpaid", RateSnapshot: 1, DueDate: day(-20)})

	instock := mustItem(t, s, model.Item{Name: "现货", Status: "balance_due", OfficialCurrency: "CNY", PurchaseType: "instock"})
	mustPayment(t, s, model.Payment{ItemID: instock.ID, Kind: "balance", Amount: 300, Currency: "CNY", Status: "unpaid", RateSnapshot: 1, DueDate: day(-20)})

	instockFuture := mustItem(t, s, model.Item{Name: "现货未到期", Status: "balance_due", OfficialCurrency: "CNY", PurchaseType: "instock"})
	mustPayment(t, s, model.Payment{ItemID: instockFuture.ID, Kind: "balance", Amount: 200, Currency: "CNY", Status: "unpaid", RateSnapshot: 1, DueDate: day(10)})

	p, err := s.GetItem(preorder.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Money.Delayed || p.Money.Overdue {
		t.Fatalf("preorder money = %+v, want delayed and not overdue", p.Money)
	}

	i, err := s.GetItem(instock.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !i.Money.Overdue || i.Money.Delayed || i.Money.DateMissing {
		t.Fatalf("instock money = %+v, want overdue only", i.Money)
	}
	if i.Money.OverdueAmount != 300 {
		t.Errorf("instock overdue amount = %v, want 300", i.Money.OverdueAmount)
	}

	f, err := s.GetItem(instockFuture.ID)
	if err != nil {
		t.Fatal(err)
	}
	if f.Money.Overdue || f.Money.Delayed || f.Money.NextDue != day(10) {
		t.Fatalf("instock future money = %+v, want upcoming only", f.Money)
	}

	stats, err := s.Stats()
	if err != nil {
		t.Fatal(err)
	}
	if stats.Totals.Delayed != 500 || stats.Totals.DelayedCount != 1 {
		t.Errorf("delayed totals = %v/%d, want 500/1", stats.Totals.Delayed, stats.Totals.DelayedCount)
	}
	if stats.Totals.Overdue != 300 || stats.Totals.OverdueCount != 1 {
		t.Errorf("overdue totals = %v/%d, want 300/1", stats.Totals.Overdue, stats.Totals.OverdueCount)
	}
	if len(stats.Delayed) != 1 || stats.Delayed[0].ItemID != preorder.ID {
		t.Fatalf("delayed rows = %+v, want only preorder", stats.Delayed)
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
