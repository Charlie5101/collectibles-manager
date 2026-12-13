package service

import (
	"sort"
	"time"

	"collectibles-manager/internal/model"
	"collectibles-manager/internal/store"
)

// Stats builds the balance dashboard payload.
func (s *Service) Stats() (*model.Stats, error) {
	items, err := s.Store.ListItems(model.ItemFilter{Sort: "updated"})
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
	rates, err := s.Store.RatesMap()
	if err != nil {
		return nil, err
	}
	mode := s.rateMode()
	today := todayDate()
	todayStr := today.Format("2006-01-02")
	currentMonth := todayStr[:7]

	itemByID := make(map[int64]*model.Item, len(items))
	grouped := make(map[int64][]model.Payment)
	for i := range items {
		itemByID[items[i].ID] = &items[i]
	}
	for i := range payments {
		enrichPaymentForItem(&payments[i], itemByID[payments[i].ItemID], rates, todayStr)
		grouped[payments[i].ItemID] = append(grouped[payments[i].ItemID], payments[i])
	}

	for i := range items {
		items[i].Payments = grouped[items[i].ID]
		if cover, ok := covers[items[i].ID]; ok {
			items[i].Cover = cover
		}
		s.enrichItem(&items[i], mode, rates)
	}

	stats := &model.Stats{
		GeneratedAt: store.Now(),
		Today:       todayStr,
		RateMode:    mode,
		Months:      []model.MonthBucket{},
		Overdue:     []model.DueRow{},
		Upcoming:    []model.DueRow{},
		Delayed:     []model.DueRow{},
		ByBrand:     []model.GroupRow{},
		ByIP:        []model.GroupRow{},
		ByCategory:  []model.GroupRow{},
		ByKind:      []model.GroupRow{},
		Composition: []model.GroupRow{},
		TopItems:    []model.ItemRow{},
		Missing:     []model.ItemRow{},
	}

	months := map[string]*model.MonthBucket{}
	brandAmounts := map[string]*model.GroupRow{}
	ipAmounts := map[string]*model.GroupRow{}
	categoryAmounts := map[string]*model.GroupRow{}
	kindAmounts := map[string]*model.GroupRow{}

	addGroup := func(target map[string]*model.GroupRow, key, label string, amount float64) {
		if key == "" {
			key = "未填写"
			label = "未填写"
		}
		if label == "" {
			label = key
		}
		row, ok := target[key]
		if !ok {
			row = &model.GroupRow{Key: key, Label: label}
			target[key] = row
		}
		row.Amount += amount
		row.Count++
	}

	var unpaidCount int
	for i := range payments {
		p := &payments[i]
		it := itemByID[p.ItemID]
		// Unpaid obligations of cancelled orders are no longer due; paid money
		// still counts as real cost.
		if p.Status != "paid" && it != nil && it.Status == "cancelled" {
			continue
		}
		amount := effectiveCNY(p, mode)
		if p.Status == "paid" {
			switch p.Kind {
			case "deposit":
				stats.Totals.DepositPaid += amount
			case "balance":
				stats.Totals.BalancePaid += amount
			case "shipping":
				stats.Totals.ShippingPaid += amount
			default:
				stats.Totals.OtherPaid += amount
			}
			continue
		}

		unpaidCount++
		stats.Totals.Outstanding += amount
		if p.Kind == "balance" {
			stats.Totals.OutstandingBalance += amount
		}
		if it != nil {
			addGroup(brandAmounts, it.Brand, it.Brand, amount)
			addGroup(ipAmounts, it.IP, it.IP, amount)
			addGroup(categoryAmounts, it.Category, it.Category, amount)
		}
		addGroup(kindAmounts, p.Kind, model.KindLabel(p.Kind), amount)

		effective := p.EffectiveDue
		days := 0
		if effective != "" {
			if due, err := time.Parse("2006-01-02", effective); err == nil {
				days = int(due.Sub(today).Hours() / 24)
			}
		}
		row := model.DueRow{
			PaymentID:   p.ID,
			ItemID:      p.ItemID,
			Kind:        p.Kind,
			Label:       p.Label,
			Currency:    p.Currency,
			Amount:      p.Amount,
			AmountCNY:   amount,
			DueDate:     effective,
			OriginalDue: p.DueDate,
			Days:        days,
			Delayed:     p.Delayed,
			DateMissing: p.DateMissing,
		}
		if it != nil {
			row.ItemName = it.Name
			row.Brand = it.Brand
			row.IP = it.IP
			row.ItemStatus = it.Status
			row.Cover = it.Cover
			row.ReleaseDate = it.ReleaseDate
			row.ActualShipDate = it.ActualShipDate
		}

		if p.Delayed {
			stats.Totals.Delayed += amount
			stats.Totals.DelayedCount++
			if p.DateMissing {
				stats.Totals.DelayedUndated += amount
			}
			stats.Delayed = append(stats.Delayed, row)
			if p.DateMissing {
				// No reliable future date: keep it in the delayed panel only.
				continue
			}
		} else if effective != "" && days < 0 {
			stats.Totals.Overdue += amount
			stats.Totals.OverdueCount++
			stats.Overdue = append(stats.Overdue, row)
		} else if effective != "" {
			stats.Upcoming = append(stats.Upcoming, row)
		} else {
			continue
		}

		if effective == "" {
			continue
		}
		month := effective[:7]
		bucket, ok := months[month]
		if !ok {
			bucket = &model.MonthBucket{Month: month}
			months[month] = bucket
		}
		bucket.Count++
		bucket.Amount += amount

		if month == currentMonth {
			stats.Totals.ThisMonth += amount
		}
		if days >= 0 && days <= 30 {
			stats.Totals.Next30 += amount
		}
		if days >= 0 && days <= 60 {
			stats.Totals.Next60 += amount
		}
		if days >= 0 && days <= 90 {
			stats.Totals.Next90 += amount
		}
	}

	stats.Totals.UnpaidCount = unpaidCount

	// Monthly buckets, chronological.
	monthKeys := make([]string, 0, len(months))
	for key := range months {
		monthKeys = append(monthKeys, key)
	}
	sort.Strings(monthKeys)
	for _, key := range monthKeys {
		b := months[key]
		b.Amount = round2(b.Amount)
		b.Overdue = key < currentMonth
		stats.Months = append(stats.Months, *b)
	}

	sort.SliceStable(stats.Overdue, func(i, j int) bool {
		return stats.Overdue[i].DueDate < stats.Overdue[j].DueDate
	})
	sort.SliceStable(stats.Upcoming, func(i, j int) bool {
		return stats.Upcoming[i].DueDate < stats.Upcoming[j].DueDate
	})
	sort.SliceStable(stats.Delayed, func(i, j int) bool {
		a, b := stats.Delayed[i], stats.Delayed[j]
		if a.DueDate == "" {
			return false
		}
		if b.DueDate == "" {
			return true
		}
		return a.DueDate < b.DueDate
	})
	if len(stats.Upcoming) > 50 {
		stats.Upcoming = stats.Upcoming[:50]
	}
	if len(stats.Overdue) > 100 {
		stats.Overdue = stats.Overdue[:100]
	}
	if len(stats.Delayed) > 100 {
		stats.Delayed = stats.Delayed[:100]
	}

	stats.ByBrand = rankGroups(brandAmounts, stats.Totals.Outstanding, 10)
	stats.ByIP = rankGroups(ipAmounts, stats.Totals.Outstanding, 10)
	stats.ByCategory = rankGroups(categoryAmounts, stats.Totals.Outstanding, 10)
	stats.ByKind = rankGroups(kindAmounts, stats.Totals.Outstanding, 10)

	// Cost composition: every CNY already paid, plus what is still due.
	stats.Composition = []model.GroupRow{
		{Key: "deposit", Label: "定金（已付）", Amount: round2(stats.Totals.DepositPaid)},
		{Key: "balance", Label: "尾款（已付）", Amount: round2(stats.Totals.BalancePaid)},
		{Key: "shipping", Label: "运费（已付）", Amount: round2(stats.Totals.ShippingPaid)},
		{Key: "other", Label: "其他（已付）", Amount: round2(stats.Totals.OtherPaid)},
		{Key: "unpaid", Label: "待付（尾款/运费）", Amount: round2(stats.Totals.Outstanding)},
	}
	var compositionTotal float64
	for _, row := range stats.Composition {
		compositionTotal += row.Amount
	}
	for i := range stats.Composition {
		if compositionTotal > 0 {
			stats.Composition[i].Percent = round2(stats.Composition[i].Amount / compositionTotal * 100)
		}
	}

	stats.Totals.PaidTotal = round2(stats.Totals.DepositPaid + stats.Totals.BalancePaid + stats.Totals.ShippingPaid + stats.Totals.OtherPaid)
	stats.Totals.TotalCost = round2(stats.Totals.PaidTotal + stats.Totals.Outstanding)
	stats.Totals.Outstanding = round2(stats.Totals.Outstanding)
	stats.Totals.OutstandingBalance = round2(stats.Totals.OutstandingBalance)
	stats.Totals.Overdue = round2(stats.Totals.Overdue)
	stats.Totals.Delayed = round2(stats.Totals.Delayed)
	stats.Totals.DelayedUndated = round2(stats.Totals.DelayedUndated)
	stats.Totals.ThisMonth = round2(stats.Totals.ThisMonth)
	stats.Totals.Next30 = round2(stats.Totals.Next30)
	stats.Totals.Next60 = round2(stats.Totals.Next60)
	stats.Totals.Next90 = round2(stats.Totals.Next90)
	stats.Totals.DepositPaid = round2(stats.Totals.DepositPaid)
	stats.Totals.BalancePaid = round2(stats.Totals.BalancePaid)
	stats.Totals.ShippingPaid = round2(stats.Totals.ShippingPaid)
	stats.Totals.OtherPaid = round2(stats.Totals.OtherPaid)

	for i := range items {
		if items[i].Status == "cancelled" {
			continue
		}
		stats.Totals.ItemCount++
		if items[i].Money.UnpaidCount > 0 {
			stats.Totals.UnpaidItemCount++
		}
		if items[i].Money.PaymentCount == 0 &&
			items[i].Status != "arrived" && items[i].Status != "sold" {
			stats.Totals.UnrecordedCount++
		}
		if items[i].Status == "balance_missing" {
			stats.Totals.BalanceMissingCount++
			stats.Missing = append(stats.Missing, model.ItemRow{
				ID:     items[i].ID,
				Name:   items[i].Name,
				Brand:  items[i].Brand,
				IP:     items[i].IP,
				Status: items[i].Status,
				Cover:  items[i].Cover,
				Paid:   items[i].Money.Paid,
			})
		}
		if items[i].Money.Unpaid > 0 {
			stats.TopItems = append(stats.TopItems, model.ItemRow{
				ID:          items[i].ID,
				Name:        items[i].Name,
				Brand:       items[i].Brand,
				IP:          items[i].IP,
				Status:      items[i].Status,
				Cover:       items[i].Cover,
				Outstanding: items[i].Money.Unpaid,
				NextDue:     items[i].Money.NextDue,
				Overdue:     items[i].Money.Overdue,
				Delayed:     items[i].Money.Delayed,
				DateMissing: items[i].Money.DateMissing,
			})
		}
	}
	sort.SliceStable(stats.TopItems, func(i, j int) bool {
		return stats.TopItems[i].Outstanding > stats.TopItems[j].Outstanding
	})
	if len(stats.TopItems) > 8 {
		stats.TopItems = stats.TopItems[:8]
	}
	sort.SliceStable(stats.Missing, func(i, j int) bool {
		return stats.Missing[i].Paid > stats.Missing[j].Paid
	})

	return stats, nil
}

func rankGroups(source map[string]*model.GroupRow, total float64, limit int) []model.GroupRow {
	out := make([]model.GroupRow, 0, len(source))
	for _, row := range source {
		row.Amount = round2(row.Amount)
		if total > 0 {
			row.Percent = round2(row.Amount / total * 100)
		}
		out = append(out, *row)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Amount == out[j].Amount {
			return out[i].Key < out[j].Key
		}
		return out[i].Amount > out[j].Amount
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}
