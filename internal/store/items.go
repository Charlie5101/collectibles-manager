package store

import (
	"database/sql"
	"fmt"
	"sort"
	"strings"

	"collectibles-manager/internal/model"
)

const itemColumns = `id, name, ip, brand, category, scale, qty, official_price, official_currency,
	channel, order_no, preorder_date, release_date, actual_ship_date, arrival_date, status, purchase_type, note, tags, created_at, updated_at`

func scanItem(scanner interface{ Scan(...any) error }) (model.Item, error) {
	var it model.Item
	err := scanner.Scan(
		&it.ID, &it.Name, &it.IP, &it.Brand, &it.Category, &it.Scale, &it.Qty,
		&it.OfficialPrice, &it.OfficialCurrency, &it.Channel, &it.OrderNo,
		&it.PreorderDate, &it.ReleaseDate, &it.ActualShipDate, &it.ArrivalDate, &it.Status,
		&it.PurchaseType, &it.Note, &it.Tags, &it.CreatedAt, &it.UpdatedAt,
	)
	return it, err
}

// itemDateColumns maps UI date-filter keys to safe column names.
var itemDateColumns = map[string]string{
	"preorder":   "preorder_date",
	"release":    "release_date",
	"actualShip": "actual_ship_date",
	"arrival":    "arrival_date",
	"created":    "created_at",
}

const statusSortExpr = `CASE status
	WHEN 'preorder' THEN 0
	WHEN 'balance_missing' THEN 1
	WHEN 'balance_due' THEN 2
	WHEN 'full_due' THEN 3
	WHEN 'balance_paid' THEN 4
	WHEN 'full_paid' THEN 5
	WHEN 'shipping' THEN 6
	WHEN 'arrived' THEN 7
	WHEN 'sold' THEN 8
	WHEN 'cancelled' THEN 9
	ELSE 99 END`

// normalizedTagsExpr normalises Chinese separators and full-width spaces so a
// tag can be matched without changing stored data.
const normalizedTagsExpr = `REPLACE(REPLACE(REPLACE(tags, '，', ','), '、', ','), '　', ' ')`

// AddTagCondition matches one complete tag inside the comma-separated tags
// string. Spaces around separators are tolerated.
func addTagCondition(where []string, args []any, tag string) ([]string, []any) {
	if tag == "" {
		return where, args
	}
	expr := `(instr(',' || ` + normalizedTagsExpr + ` || ',', ?) > 0 OR ` +
		`instr(',' || ` + normalizedTagsExpr + ` || ',', ?) > 0 OR ` +
		`instr(',' || ` + normalizedTagsExpr + ` || ',', ?) > 0 OR ` +
		`instr(',' || ` + normalizedTagsExpr + ` || ',', ?) > 0)`
	where = append(where, expr)
	args = append(args, ","+tag+",", ", "+tag+",", ","+tag+" ,", ", "+tag+" ,")
	return where, args
}

func parseTagList(value string) []string {
	replacer := strings.NewReplacer("，", ",", "、", ",")
	seen := map[string]bool{}
	out := make([]string, 0)
	for _, part := range strings.Split(replacer.Replace(value), ",") {
		part = strings.TrimSpace(strings.ReplaceAll(part, "　", " "))
		if part == "" {
			continue
		}
		key := strings.ToLower(part)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, part)
	}
	return out
}

func splitTags(value string) []string {
	out := parseTagList(value)
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i]) < strings.ToLower(out[j])
	})
	return out
}

// ListItems returns items matching the filter, newest updated first by default.
func (s *Store) ListItems(f model.ItemFilter) ([]model.Item, error) {
	var where []string
	var args []any
	if q := strings.TrimSpace(f.Q); q != "" {
		like := "%" + q + "%"
		where = append(where, `(name LIKE ? OR ip LIKE ? OR brand LIKE ? OR tags LIKE ? OR note LIKE ? OR order_no LIKE ?)`)
		args = append(args, like, like, like, like, like, like)
	}
	if f.Status != "" {
		where = append(where, `status = ?`)
		args = append(args, f.Status)
	}
	if f.Brand != "" {
		where = append(where, `brand = ?`)
		args = append(args, f.Brand)
	}
	if f.IP != "" {
		where = append(where, `ip = ?`)
		args = append(args, f.IP)
	}
	if f.Category != "" {
		where = append(where, `category = ?`)
		args = append(args, f.Category)
	}
	if f.PurchaseType != "" {
		where = append(where, `purchase_type = ?`)
		args = append(args, f.PurchaseType)
	}
	if f.Scale != "" {
		where = append(where, `scale = ?`)
		args = append(args, f.Scale)
	}
	if f.Channel != "" {
		where = append(where, `channel = ?`)
		args = append(args, f.Channel)
	}
	if f.Tag != "" {
		where, args = addTagCondition(where, args, f.Tag)
	}
	if column, ok := itemDateColumns[f.DateField]; ok {
		if f.DateFrom != "" {
			where = append(where, `date(`+column+`) >= ?`)
			args = append(args, f.DateFrom)
		}
		if f.DateTo != "" {
			where = append(where, `date(`+column+`) <= ?`)
			args = append(args, f.DateTo)
		}
	}
	// PriceMin/PriceMax are applied by the service layer after currency
	// conversion, so they are intentionally ignored here.

	order := "updated_at DESC, id DESC"
	switch f.Sort {
	case "created":
		order = "created_at DESC, id DESC"
	case "name":
		order = "name COLLATE NOCASE ASC, id DESC"
	case "name_desc":
		order = "name COLLATE NOCASE DESC, id DESC"
	case "price":
		order = "official_price DESC, id DESC"
	case "price_asc":
		order = "official_price ASC, id DESC"
	case "preorder_desc":
		order = "CASE WHEN preorder_date='' THEN 1 ELSE 0 END ASC, preorder_date DESC, id DESC"
	case "preorder_asc":
		order = "CASE WHEN preorder_date='' THEN 1 ELSE 0 END ASC, preorder_date ASC, id DESC"
	case "arrival_desc":
		order = "CASE WHEN arrival_date='' THEN 1 ELSE 0 END ASC, arrival_date DESC, id DESC"
	case "release_asc":
		order = "CASE WHEN release_date='' THEN 1 ELSE 0 END ASC, release_date ASC, id DESC"
	case "actual_ship_desc":
		order = "CASE WHEN actual_ship_date='' THEN 1 ELSE 0 END ASC, actual_ship_date DESC, id DESC"
	case "status":
		order = statusSortExpr + " ASC, updated_at DESC, id DESC"
	case "category":
		order = "CASE WHEN category='' THEN 1 ELSE 0 END ASC, category COLLATE NOCASE ASC, name COLLATE NOCASE ASC, id DESC"
	case "brand":
		order = "CASE WHEN brand='' THEN 1 ELSE 0 END ASC, brand COLLATE NOCASE ASC, name COLLATE NOCASE ASC, id DESC"
	case "ip":
		order = "CASE WHEN ip='' THEN 1 ELSE 0 END ASC, ip COLLATE NOCASE ASC, name COLLATE NOCASE ASC, id DESC"
	case "scale":
		order = "CASE WHEN scale='' THEN 1 ELSE 0 END ASC, scale COLLATE NOCASE ASC, name COLLATE NOCASE ASC, id DESC"
	case "manual":
		order = "sort_order ASC, updated_at DESC, id DESC"
	case "updated":
		order = "updated_at DESC, id DESC"
	}

	query := `SELECT ` + itemColumns + ` FROM items`
	if len(where) > 0 {
		query += ` WHERE ` + strings.Join(where, ` AND `)
	}
	query += ` ORDER BY ` + order

	rows, err := s.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]model.Item, 0)
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// ReorderItems saves a manual ordering. The list must contain every item so a
// filtered view cannot accidentally scramble the global order.
func (s *Store) ReorderItems(ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var total int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM items`).Scan(&total); err != nil {
		return err
	}
	if total != len(ids) {
		return fmt.Errorf("收藏品列表已变化，请刷新后重试")
	}
	seen := make(map[int64]bool, len(ids))
	for index, id := range ids {
		if seen[id] {
			return fmt.Errorf("排序列表包含重复收藏品")
		}
		seen[id] = true
		res, err := tx.Exec(`UPDATE items SET sort_order=? WHERE id=?`, index, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
	}
	return tx.Commit()
}

var bulkRenameColumns = map[string]string{
	"ip":       "ip",
	"brand":    "brand",
	"category": "category",
	"channel":  "channel",
}

// BulkRename replaces one field value across all matching items.
func (s *Store) BulkRename(field, from, to string) (int64, error) {
	if field == "tag" {
		return s.bulkRenameTag(from, to)
	}
	column, ok := bulkRenameColumns[field]
	if !ok {
		return 0, fmt.Errorf("不支持的字段")
	}
	res, err := s.DB.Exec(`UPDATE items SET `+column+`=? WHERE `+column+`=?`, to, from)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Store) bulkRenameTag(from, to string) (int64, error) {
	if from == to {
		return 0, nil
	}
	rows, err := s.DB.Query(`SELECT id, tags FROM items WHERE tags <> ''`)
	if err != nil {
		return 0, err
	}
	type tagRow struct {
		id   int64
		tags string
	}
	var all []tagRow
	for rows.Next() {
		var row tagRow
		if err := rows.Scan(&row.id, &row.tags); err != nil {
			rows.Close()
			return 0, err
		}
		all = append(all, row)
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}

	tx, err := s.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var updated int64
	for _, row := range all {
		tokens := parseTagList(row.tags)
		next := make([]string, 0, len(tokens)+1)
		replaced := false
		for _, token := range tokens {
			if strings.EqualFold(token, from) {
				replaced = true
				if to != "" {
					next = append(next, to)
				}
				continue
			}
			next = append(next, token)
		}
		if !replaced {
			continue
		}
		next = parseTagList(strings.Join(next, ","))
		value := strings.Join(next, ", ")
		if value == row.tags {
			continue
		}
		if _, err := tx.Exec(`UPDATE items SET tags=? WHERE id=?`, value, row.id); err != nil {
			return 0, err
		}
		updated++
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return updated, nil
}

// GetItem loads one item with its images and payments.
func (s *Store) GetItem(id int64) (*model.Item, error) {
	row := s.DB.QueryRow(`SELECT `+itemColumns+` FROM items WHERE id=?`, id)
	it, err := scanItem(row)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	images, err := s.ListImages(id)
	if err != nil {
		return nil, err
	}
	it.Images = images
	pays, err := s.ListPaymentsByItem(id)
	if err != nil {
		return nil, err
	}
	it.Payments = pays
	if len(images) > 0 {
		it.Cover = images[0].Filename
		for _, img := range images {
			if img.IsPrimary {
				it.Cover = img.Filename
				break
			}
		}
	}
	return &it, nil
}

// CreateItem inserts a new item and returns it.
func (s *Store) CreateItem(it *model.Item) (*model.Item, error) {
	now := Now()
	if it.Status == "" {
		it.Status = "preorder"
	}
	if it.Qty <= 0 {
		it.Qty = 1
	}
	if it.OfficialCurrency == "" {
		it.OfficialCurrency = "CNY"
	}
	if it.PurchaseType == "" {
		it.PurchaseType = "preorder"
	}
	var sortOrder int
	_ = s.DB.QueryRow(`SELECT COALESCE(MAX(sort_order),0)+1 FROM items`).Scan(&sortOrder)
	res, err := s.DB.Exec(`INSERT INTO items
		(name, ip, brand, category, scale, qty, official_price, official_currency,
		 channel, order_no, preorder_date, release_date, actual_ship_date, arrival_date, status, purchase_type, note, tags, sort_order, created_at, updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		it.Name, it.IP, it.Brand, it.Category, it.Scale, it.Qty, it.OfficialPrice, it.OfficialCurrency,
		it.Channel, it.OrderNo, it.PreorderDate, it.ReleaseDate, it.ActualShipDate, it.ArrivalDate, it.Status, it.PurchaseType, it.Note, it.Tags, sortOrder, now, now,
	)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetItem(id)
}

// UpdateItem replaces the editable fields of an item.
func (s *Store) UpdateItem(it *model.Item) (*model.Item, error) {
	if it.Qty <= 0 {
		it.Qty = 1
	}
	if it.OfficialCurrency == "" {
		it.OfficialCurrency = "CNY"
	}
	if it.PurchaseType == "" {
		it.PurchaseType = "preorder"
	}
	res, err := s.DB.Exec(`UPDATE items SET
		name=?, ip=?, brand=?, category=?, scale=?, qty=?, official_price=?, official_currency=?,
		channel=?, order_no=?, preorder_date=?, release_date=?, actual_ship_date=?, arrival_date=?, status=?, purchase_type=?, note=?, tags=?, updated_at=?
		WHERE id=?`,
		it.Name, it.IP, it.Brand, it.Category, it.Scale, it.Qty, it.OfficialPrice, it.OfficialCurrency,
		it.Channel, it.OrderNo, it.PreorderDate, it.ReleaseDate, it.ActualShipDate, it.ArrivalDate, it.Status, it.PurchaseType, it.Note, it.Tags, Now(), it.ID,
	)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	return s.GetItem(it.ID)
}

// DeleteItem removes an item, its payments and images.
func (s *Store) DeleteItem(id int64) error {
	res, err := s.DB.Exec(`DELETE FROM items WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// Facets returns distinct brands, IPs, categories and other filter values.
func (s *Store) Facets() (model.Facets, error) {
	var out model.Facets
	collect := func(column string) ([]string, error) {
		rows, err := s.DB.Query(fmt.Sprintf(`SELECT DISTINCT %s FROM items WHERE %s <> '' ORDER BY %s COLLATE NOCASE`, column, column, column))
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		values := make([]string, 0)
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				return nil, err
			}
			values = append(values, v)
		}
		return values, rows.Err()
	}
	var err error
	if out.Brands, err = collect("brand"); err != nil {
		return out, err
	}
	if out.IPs, err = collect("ip"); err != nil {
		return out, err
	}
	if out.Categories, err = collect("category"); err != nil {
		return out, err
	}
	if out.Scales, err = collect("scale"); err != nil {
		return out, err
	}
	if out.Channels, err = collect("channel"); err != nil {
		return out, err
	}
	if out.Tags, err = s.collectFacetTags(); err != nil {
		return out, err
	}
	return out, nil
}

func (s *Store) collectFacetTags() ([]string, error) {
	rows, err := s.DB.Query(`SELECT tags FROM items WHERE tags <> ''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[string]bool{}
	all := make([]string, 0)
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		for _, tag := range splitTags(value) {
			key := strings.ToLower(tag)
			if seen[key] {
				continue
			}
			seen[key] = true
			all = append(all, tag)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(all, func(i, j int) bool {
		return strings.ToLower(all[i]) < strings.ToLower(all[j])
	})
	return all, nil
}

// AllPayments returns every payment, used to enrich list views in one query.
func (s *Store) AllPayments() ([]model.Payment, error) {
	rows, err := s.DB.Query(`SELECT id, item_id, kind, label, amount, currency, rate_snapshot,
		due_date, paid_date, status, note, created_at FROM payments ORDER BY due_date, id`)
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

// CoverMap returns the primary image filename for every item, falling back to
// the first uploaded image when no primary is marked.
func (s *Store) CoverMap() (map[int64]string, error) {
	rows, err := s.DB.Query(`SELECT item_id, filename FROM images ORDER BY item_id, is_primary DESC, sort, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[int64]string)
	for rows.Next() {
		var itemID int64
		var name string
		if err := rows.Scan(&itemID, &name); err != nil {
			return nil, err
		}
		if _, ok := out[itemID]; !ok {
			out[itemID] = name
		}
	}
	return out, nil
}
