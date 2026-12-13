package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"net/http"
	"strings"
	"time"

	"collectibles-manager/internal/model"
	"collectibles-manager/internal/store"
)

// Service enriches raw store rows with money values and statistics.
type Service struct {
	Store   *store.Store
	Version string
}

func New(st *store.Store, version string) *Service {
	return &Service{Store: st, Version: version}
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// rateOf returns the current rate of a currency to CNY, defaulting to 1.
func rateOf(code string, rates map[string]float64) float64 {
	if code == "" || code == "CNY" {
		return 1
	}
	if r, ok := rates[code]; ok && r > 0 {
		return r
	}
	return 1
}

// enrichPayment fills the CNY amounts using the snapshot and the current rate.
func enrichPayment(p *model.Payment, rates map[string]float64) {
	cur := rateOf(p.Currency, rates)
	snap := p.RateSnapshot
	if snap <= 0 {
		snap = cur
	}
	p.AmountCNY = round2(p.Amount * snap)
	p.AmountCNYLive = round2(p.Amount * cur)
}

// effectiveCNY is the amount used in statistics: paid money uses the rate it
// was booked at, unpaid money follows the configured rate mode.
func effectiveCNY(p *model.Payment, mode string) float64 {
	if p.Status == "paid" {
		if p.AmountCNY > 0 {
			return p.AmountCNY
		}
		return p.AmountCNYLive
	}
	if mode == "snapshot" && p.AmountCNY > 0 {
		return p.AmountCNY
	}
	return p.AmountCNYLive
}

func todayDate() time.Time {
	now := time.Now()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
}

func addDays(date string, days int) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return ""
	}
	return t.AddDate(0, 0, days).Format("2006-01-02")
}

type paymentDue struct {
	Original    string
	Effective   string
	Delayed     bool
	DateMissing bool
}

// paymentDueFor applies the release-date grace rule to balance payments:
//   - no actual shipping date: never overdue (delayed/pending)
//   - with actual shipping date: overdue from max(original due, shipping + 7 days)
func paymentDueFor(p *model.Payment, it *model.Item, today string) paymentDue {
	due := paymentDue{Original: p.DueDate, Effective: p.DueDate}
	if p.Kind != "balance" || p.Status == "paid" || it == nil {
		return due
	}
	if it.PurchaseType == "instock" {
		// In-stock goods are already available; the original due date applies
		// directly and there is no shipping grace period.
		return due
	}
	if it.ActualShipDate == "" {
		if p.DueDate != "" && p.DueDate >= today {
			return due
		}
		return paymentDue{Original: p.DueDate, Delayed: true, DateMissing: true}
	}
	effective := addDays(it.ActualShipDate, 7)
	if effective == "" {
		return due
	}
	if p.DueDate != "" && p.DueDate > effective {
		effective = p.DueDate
	}
	due.Effective = effective
	if effective < today {
		return due
	}
	if p.DueDate != "" && p.DueDate < today {
		due.Delayed = true
	}
	return due
}

func enrichPaymentForItem(p *model.Payment, it *model.Item, rates map[string]float64, today string) {
	enrichPayment(p, rates)
	due := paymentDueFor(p, it, today)
	p.EffectiveDue = due.Effective
	p.Delayed = due.Delayed
	p.DateMissing = due.DateMissing
}

// enrichItem computes ItemMoney from its payments.
func (s *Service) enrichItem(it *model.Item, mode string, rates map[string]float64) {
	it.Money = model.ItemMoney{RateMode: mode}
	it.Money.OfficialCNY = round2(it.OfficialPrice * rateOf(it.OfficialCurrency, rates))
	if len(it.Payments) == 0 {
		return
	}

	today := todayDate()
	todayStr := today.Format("2006-01-02")
	var paidTotal float64
	for i := range it.Payments {
		p := &it.Payments[i]
		enrichPaymentForItem(p, it, rates, todayStr)
		amount := effectiveCNY(p, mode)
		it.Money.PaymentCount++
		if p.Status == "paid" {
			paidTotal += amount
			switch p.Kind {
			case "deposit":
				it.Money.DepositPaid += amount
			case "balance":
				it.Money.BalancePaid += amount
			case "shipping":
				it.Money.ShippingPaid += amount
			default:
				it.Money.OtherPaid += amount
			}
			continue
		}

		it.Money.Unpaid += amount
		it.Money.UnpaidCount++
		if p.Kind == "balance" {
			it.Money.OutstandingBalance += amount
		}
		if p.Delayed {
			it.Money.Delayed = true
			it.Money.DelayedAmount += amount
			if p.DateMissing {
				it.Money.DateMissing = true
			}
		} else if p.EffectiveDue != "" && p.EffectiveDue < todayStr {
			it.Money.Overdue = true
			it.Money.OverdueAmount += amount
		}
		if p.EffectiveDue != "" {
			if it.Money.NextDue == "" || p.EffectiveDue < it.Money.NextDue {
				it.Money.NextDue = p.EffectiveDue
			}
		}
	}

	it.Money.Paid = round2(paidTotal)
	it.Money.Unpaid = round2(it.Money.Unpaid)
	it.Money.Total = round2(it.Money.Paid + it.Money.Unpaid)
	it.Money.DepositPaid = round2(it.Money.DepositPaid)
	it.Money.BalancePaid = round2(it.Money.BalancePaid)
	it.Money.ShippingPaid = round2(it.Money.ShippingPaid)
	it.Money.OtherPaid = round2(it.Money.OtherPaid)
	it.Money.OutstandingBalance = round2(it.Money.OutstandingBalance)
	it.Money.OverdueAmount = round2(it.Money.OverdueAmount)
	it.Money.DelayedAmount = round2(it.Money.DelayedAmount)
	if it.Money.Total > 0 {
		it.Money.Progress = round2(it.Money.Paid / it.Money.Total * 100)
	}
}

// GetItem loads and enriches one item.
func (s *Service) GetItem(id int64) (*model.Item, error) {
	it, err := s.Store.GetItem(id)
	if err != nil {
		return nil, err
	}
	rates, err := s.Store.RatesMap()
	if err != nil {
		return nil, err
	}
	s.enrichItem(it, s.rateMode(), rates)
	return it, nil
}

// ListItems loads and enriches items with covers.
func (s *Service) ListItems(f model.ItemFilter) ([]model.Item, error) {
	items, err := s.Store.ListItems(f)
	if err != nil {
		return nil, err
	}
	rates, err := s.Store.RatesMap()
	if err != nil {
		return nil, err
	}
	payments, err := s.Store.AllPayments()
	if err != nil {
		return nil, err
	}
	covers, err := s.Store.CoverMap()
	if err != nil {
		return nil, err
	}
	grouped := make(map[int64][]model.Payment)
	for _, p := range payments {
		grouped[p.ItemID] = append(grouped[p.ItemID], p)
	}
	mode := s.rateMode()
	for i := range items {
		items[i].Payments = grouped[items[i].ID]
		if cover, ok := covers[items[i].ID]; ok {
			items[i].Cover = cover
		}
		s.enrichItem(&items[i], mode, rates)
	}
	// Price filtering uses the displayed CNY value so mixed currencies compare
	// consistently. A zero bound means unbounded.
	if f.PriceMin > 0 || f.PriceMax > 0 {
		min, max := f.PriceMin, f.PriceMax
		if min > 0 && max > 0 && min > max {
			min, max = max, min
		}
		filtered := make([]model.Item, 0, len(items))
		for _, item := range items {
			price := item.Money.OfficialCNY
			if min > 0 && price < min {
				continue
			}
			if max > 0 && price > max {
				continue
			}
			filtered = append(filtered, item)
		}
		items = filtered
	}
	return items, nil
}

func (s *Service) rateMode() string {
	mode := s.Store.GetSetting("rate_mode", "current")
	if mode != "current" && mode != "snapshot" {
		return "current"
	}
	return mode
}

// Meta returns dictionaries plus currencies for the UI.
func (s *Service) Meta() (model.Meta, error) {
	currencies, err := s.Store.ListCurrencies()
	if err != nil {
		return model.Meta{}, err
	}
	return model.Meta{
		Statuses:      model.Statuses,
		PurchaseTypes: model.PurchaseTypes,
		Categories:    model.Categories,
		PaymentKinds:  model.PaymentKinds,
		Currencies:    currencies,
		RateModes:     model.RateModes,
	}, nil
}

// Settings returns the settings view with LAN URLs.
func (s *Service) Settings() (model.Settings, error) {
	st, err := s.Store.Settings(s.Version)
	if err != nil {
		return st, err
	}
	if st.LANEnabled {
		st.LANURLs = LocalURLs(st.LANPort)
	}
	return st, nil
}

// SaveSettings persists the editable settings.
func (s *Service) SaveSettings(rateMode, screenshotMode string, verboseLog, lanEnabled bool, lanPort int, lanToken string) (model.Settings, error) {
	if rateMode == "current" || rateMode == "snapshot" {
		if err := s.Store.SetSetting("rate_mode", rateMode); err != nil {
			return model.Settings{}, err
		}
	}
	if screenshotMode != "system" && screenshotMode != "custom" {
		screenshotMode = "custom"
	}
	if err := s.Store.SetSetting("screenshot_mode", screenshotMode); err != nil {
		return model.Settings{}, err
	}
	if err := s.Store.SetSetting("verbose_log", map[bool]string{true: "1", false: "0"}[verboseLog]); err != nil {
		return model.Settings{}, err
	}
	if lanPort < 1 || lanPort > 65535 {
		lanPort = 8787
	}
	if strings.TrimSpace(lanToken) == "" {
		lanToken = s.Store.GetSetting("lan_token", "")
	}
	if err := s.Store.SetSetting("lan_enabled", map[bool]string{true: "1", false: "0"}[lanEnabled]); err != nil {
		return model.Settings{}, err
	}
	if err := s.Store.SetSetting("lan_port", fmt.Sprintf("%d", lanPort)); err != nil {
		return model.Settings{}, err
	}
	if err := s.Store.SetSetting("lan_token", lanToken); err != nil {
		return model.Settings{}, err
	}
	return s.Settings()
}

func LocalURLs(port int) []string {
	var urls []string
	ifaces, err := net.Interfaces()
	if err != nil {
		return urls
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok || ipNet.IP.To4() == nil {
				continue
			}
			urls = append(urls, fmt.Sprintf("http://%s:%d", ipNet.IP.String(), port))
		}
	}
	return urls
}

type rateResponse struct {
	Result            string             `json:"result"`
	TimeLastUpdateUTC string             `json:"time_last_update_utc"`
	Rates             map[string]float64 `json:"rates"`
}

// RefreshRates fetches live rates from open.er-api.com and stores them.
func (s *Service) RefreshRates(ctx context.Context) ([]model.Currency, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://open.er-api.com/v6/latest/CNY", nil)
	if err != nil {
		return nil, "", err
	}
	client := &http.Client{Timeout: 12 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("联网更新失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("汇率服务返回 %d", resp.StatusCode)
	}
	var payload rateResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, "", fmt.Errorf("解析汇率失败：%w", err)
	}
	if payload.Result != "success" || len(payload.Rates) == 0 {
		return nil, "", fmt.Errorf("汇率服务结果异常")
	}
	updatedAt := payload.TimeLastUpdateUTC
	if updatedAt == "" {
		updatedAt = store.Now()
	}
	if err := s.Store.ApplyLiveRates(payload.Rates, updatedAt); err != nil {
		return nil, "", err
	}
	currencies, err := s.Store.ListCurrencies()
	return currencies, updatedAt, err
}
