package store

import (
	"database/sql"
	"errors"

	"collectibles-manager/internal/model"
)

// ErrNotFound is returned when a row does not exist.
var ErrNotFound = errors.New("not found")

func scanPayment(scanner interface{ Scan(...any) error }) (model.Payment, error) {
	var p model.Payment
	err := scanner.Scan(
		&p.ID, &p.ItemID, &p.Kind, &p.Label, &p.Amount, &p.Currency, &p.RateSnapshot,
		&p.DueDate, &p.PaidDate, &p.Status, &p.Note, &p.CreatedAt,
	)
	return p, err
}

// ListPaymentsByItem returns payments belonging to one item.
func (s *Store) ListPaymentsByItem(itemID int64) ([]model.Payment, error) {
	rows, err := s.DB.Query(`SELECT id, item_id, kind, label, amount, currency, rate_snapshot,
		due_date, paid_date, status, note, created_at FROM payments WHERE item_id=? ORDER BY
		CASE WHEN due_date='' THEN 1 ELSE 0 END, due_date, id`, itemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.Payment, 0)
	for rows.Next() {
		p, err := scanPayment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetPayment returns a single payment.
func (s *Store) GetPayment(id int64) (*model.Payment, error) {
	row := s.DB.QueryRow(`SELECT id, item_id, kind, label, amount, currency, rate_snapshot,
		due_date, paid_date, status, note, created_at FROM payments WHERE id=?`, id)
	p, err := scanPayment(row)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// CreatePayment inserts a payment and touches the parent item.
func (s *Store) CreatePayment(p *model.Payment) (*model.Payment, error) {
	if p.Kind == "" {
		p.Kind = "balance"
	}
	if p.Currency == "" {
		p.Currency = "CNY"
	}
	if p.RateSnapshot <= 0 {
		p.RateSnapshot = 1
	}
	if p.Status != "paid" {
		p.Status = "unpaid"
	}
	if p.Status == "paid" && p.PaidDate == "" {
		p.PaidDate = Today()
	}
	if p.Status == "unpaid" {
		p.PaidDate = ""
	}
	now := Now()
	res, err := s.DB.Exec(`INSERT INTO payments(item_id, kind, label, amount, currency, rate_snapshot,
		due_date, paid_date, status, note, created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		p.ItemID, p.Kind, p.Label, p.Amount, p.Currency, p.RateSnapshot,
		p.DueDate, p.PaidDate, p.Status, p.Note, now,
	)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetPayment(id)
}

// UpdatePayment replaces an existing payment.
func (s *Store) UpdatePayment(p *model.Payment) (*model.Payment, error) {
	if p.Kind == "" {
		p.Kind = "balance"
	}
	if p.Currency == "" {
		p.Currency = "CNY"
	}
	if p.RateSnapshot <= 0 {
		p.RateSnapshot = 1
	}
	if p.Status != "paid" {
		p.Status = "unpaid"
	}
	if p.Status == "paid" && p.PaidDate == "" {
		p.PaidDate = Today()
	}
	if p.Status == "unpaid" {
		p.PaidDate = ""
	}
	res, err := s.DB.Exec(`UPDATE payments SET kind=?, label=?, amount=?, currency=?, rate_snapshot=?,
		due_date=?, paid_date=?, status=?, note=? WHERE id=?`,
		p.Kind, p.Label, p.Amount, p.Currency, p.RateSnapshot,
		p.DueDate, p.PaidDate, p.Status, p.Note, p.ID,
	)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	return s.GetPayment(p.ID)
}

// DeletePayment removes a payment.
func (s *Store) DeletePayment(id int64) error {
	res, err := s.DB.Exec(`DELETE FROM payments WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
