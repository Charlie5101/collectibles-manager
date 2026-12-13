package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"collectibles-manager/internal/model"
)

// ListCurrencies returns all currencies ordered with CNY first.
func (s *Store) ListCurrencies() ([]model.Currency, error) {
	rows, err := s.DB.Query(`SELECT code, name, symbol, rate_to_cny, updated_at, is_base
		FROM currencies ORDER BY is_base DESC, code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.Currency, 0)
	for rows.Next() {
		var c model.Currency
		var base int
		if err := rows.Scan(&c.Code, &c.Name, &c.Symbol, &c.RateToCNY, &c.UpdatedAt, &base); err != nil {
			return nil, err
		}
		c.IsBase = base == 1
		out = append(out, c)
	}
	return out, rows.Err()
}

// RatesMap returns the current rate to CNY keyed by currency code.
func (s *Store) RatesMap() (map[string]float64, error) {
	rows, err := s.DB.Query(`SELECT code, rate_to_cny FROM currencies`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]float64)
	for rows.Next() {
		var code string
		var rate float64
		if err := rows.Scan(&code, &rate); err != nil {
			return nil, err
		}
		out[code] = rate
	}
	return out, nil
}

// GetCurrency returns one currency.
func (s *Store) GetCurrency(code string) (*model.Currency, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	var c model.Currency
	var base int
	err := s.DB.QueryRow(`SELECT code, name, symbol, rate_to_cny, updated_at, is_base FROM currencies WHERE code=?`, code).
		Scan(&c.Code, &c.Name, &c.Symbol, &c.RateToCNY, &c.UpdatedAt, &base)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	c.IsBase = base == 1
	return &c, nil
}

// UpsertCurrency inserts or updates a currency. The base currency rate is pinned to 1.
func (s *Store) UpsertCurrency(c *model.Currency) error {
	c.Code = strings.ToUpper(strings.TrimSpace(c.Code))
	if c.Code == "" {
		return errors.New("currency code is required")
	}
	if c.Code == "CNY" {
		c.RateToCNY = 1
		c.IsBase = true
	} else {
		c.IsBase = false
	}
	if c.RateToCNY <= 0 {
		return errors.New("exchange rate must be greater than zero")
	}
	if c.UpdatedAt == "" {
		c.UpdatedAt = Now()
	}
	_, err := s.DB.Exec(`INSERT INTO currencies(code, name, symbol, rate_to_cny, updated_at, is_base)
		VALUES(?,?,?,?,?,?)
		ON CONFLICT(code) DO UPDATE SET name=excluded.name, symbol=excluded.symbol,
			rate_to_cny=excluded.rate_to_cny, updated_at=excluded.updated_at, is_base=excluded.is_base`,
		c.Code, c.Name, c.Symbol, c.RateToCNY, c.UpdatedAt, boolInt(c.IsBase),
	)
	return err
}

// DeleteCurrency removes a non-base currency that is not referenced anymore.
func (s *Store) DeleteCurrency(code string) error {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "CNY" {
		return errors.New("cannot delete the base currency")
	}
	var used int
	if err := s.DB.QueryRow(`SELECT
		(SELECT COUNT(*) FROM items WHERE official_currency=?) +
		(SELECT COUNT(*) FROM payments WHERE currency=?)`, code, code).Scan(&used); err != nil {
		return err
	}
	if used > 0 {
		return fmt.Errorf("该币种仍被 %d 条记录使用，无法删除", used)
	}
	res, err := s.DB.Exec(`DELETE FROM currencies WHERE code=?`, code)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ApplyLiveRates stores CN-based rates (foreign per 1 CNY) converted to CNY per unit.
func (s *Store) ApplyLiveRates(perCNY map[string]float64, updatedAt string) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	rows, err := tx.Query(`SELECT code FROM currencies WHERE is_base=0`)
	if err != nil {
		return err
	}
	var codes []string
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			rows.Close()
			return err
		}
		codes = append(codes, code)
	}
	rows.Close()

	for _, code := range codes {
		perCNYRate, ok := perCNY[code]
		if !ok || perCNYRate <= 0 {
			continue
		}
		rate := 1 / perCNYRate
		if _, err := tx.Exec(`UPDATE currencies SET rate_to_cny=?, updated_at=? WHERE code=?`, rate, updatedAt, code); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`INSERT INTO settings(key, value) VALUES('rates_updated_at', ?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`, updatedAt); err != nil {
		return err
	}
	return tx.Commit()
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
