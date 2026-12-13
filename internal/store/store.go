package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"collectibles-manager/internal/model"
)

// Store owns the SQLite database and the on-disk data directory.
type Store struct {
	DB      *sql.DB
	DataDir string
	dbPath  string
}

const schema = `
CREATE TABLE IF NOT EXISTS currencies (
    code        TEXT PRIMARY KEY,
    name        TEXT NOT NULL DEFAULT '',
    symbol      TEXT NOT NULL DEFAULT '',
    rate_to_cny REAL NOT NULL DEFAULT 1,
    updated_at  TEXT NOT NULL DEFAULT '',
    is_base     INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS items (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    name              TEXT NOT NULL,
    ip                TEXT NOT NULL DEFAULT '',
    brand             TEXT NOT NULL DEFAULT '',
    category          TEXT NOT NULL DEFAULT '',
    scale             TEXT NOT NULL DEFAULT '',
    qty               INTEGER NOT NULL DEFAULT 1,
    official_price    REAL NOT NULL DEFAULT 0,
    official_currency TEXT NOT NULL DEFAULT 'CNY',
    channel           TEXT NOT NULL DEFAULT '',
    order_no          TEXT NOT NULL DEFAULT '',
    preorder_date     TEXT NOT NULL DEFAULT '',
    release_date      TEXT NOT NULL DEFAULT '',
    arrival_date      TEXT NOT NULL DEFAULT '',
    status            TEXT NOT NULL DEFAULT 'preorder',
    note              TEXT NOT NULL DEFAULT '',
    tags              TEXT NOT NULL DEFAULT '',
    created_at        TEXT NOT NULL,
    updated_at        TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_items_status ON items(status);
CREATE INDEX IF NOT EXISTS idx_items_brand ON items(brand);
CREATE INDEX IF NOT EXISTS idx_items_ip ON items(ip);

CREATE TABLE IF NOT EXISTS payments (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    item_id       INTEGER NOT NULL REFERENCES items(id) ON DELETE CASCADE,
    kind          TEXT NOT NULL DEFAULT 'balance',
    label         TEXT NOT NULL DEFAULT '',
    amount        REAL NOT NULL DEFAULT 0,
    currency      TEXT NOT NULL DEFAULT 'CNY',
    rate_snapshot REAL NOT NULL DEFAULT 1,
    due_date      TEXT NOT NULL DEFAULT '',
    paid_date     TEXT NOT NULL DEFAULT '',
    status        TEXT NOT NULL DEFAULT 'unpaid',
    note          TEXT NOT NULL DEFAULT '',
    created_at    TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_payments_item ON payments(item_id);
CREATE INDEX IF NOT EXISTS idx_payments_due ON payments(due_date);

CREATE TABLE IF NOT EXISTS images (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    item_id    INTEGER NOT NULL REFERENCES items(id) ON DELETE CASCADE,
    filename   TEXT NOT NULL,
    sort       INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_images_item ON images(item_id);

CREATE TABLE IF NOT EXISTS settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL DEFAULT ''
);
`

// Open creates the data directory, opens the database, migrates and seeds it.
func Open(dataDir string) (*Store, error) {
	dataDir, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, err
	}
	for _, dir := range []string{dataDir, filepath.Join(dataDir, "images"), filepath.Join(dataDir, "backups"), filepath.Join(dataDir, "logs")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create %s: %w", dir, err)
		}
	}

	dbPath := filepath.Join(dataDir, "collection.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	// A single connection keeps PRAGMAs (notably foreign_keys) consistent and
	// avoids write contention for this single-user app.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	for _, pragma := range []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA busy_timeout=5000",
		"PRAGMA foreign_keys=ON",
		"PRAGMA synchronous=NORMAL",
	} {
		if _, err := db.Exec(pragma); err != nil {
			db.Close()
			return nil, fmt.Errorf("%s: %w", pragma, err)
		}
	}

	s := &Store{DB: db, DataDir: dataDir, dbPath: dbPath}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.seed(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close flushes WAL state and closes the connection.
func (s *Store) Close() error {
	if s.DB == nil {
		return nil
	}
	_, _ = s.DB.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
	return s.DB.Close()
}

func (s *Store) migrate() error {
	var version int
	if err := s.DB.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version >= 8 {
		return nil
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if version < 1 {
		if _, err := tx.Exec(schema); err != nil {
			return fmt.Errorf("create schema: %w", err)
		}
		version = 1
	}
	if version < 2 {
		// 1.0.2 introduced full-payment statuses. Normalise existing rows once.
		if _, err := tx.Exec(`
			UPDATE items SET status='full_due'
			WHERE status='balance_due'
			  AND EXISTS (SELECT 1 FROM payments p WHERE p.item_id=items.id AND p.kind='balance' AND p.status='unpaid')
			  AND NOT EXISTS (SELECT 1 FROM payments p WHERE p.item_id=items.id AND p.kind='deposit' AND p.amount > 0)
		`); err != nil {
			return fmt.Errorf("normalize full due status: %w", err)
		}
		if _, err := tx.Exec(`
			UPDATE items SET status='full_paid'
			WHERE status='balance_paid'
			  AND EXISTS (SELECT 1 FROM payments p WHERE p.item_id=items.id AND p.kind='balance' AND p.status='paid')
			  AND NOT EXISTS (SELECT 1 FROM payments p WHERE p.item_id=items.id AND p.kind='deposit' AND p.amount > 0)
			  AND NOT EXISTS (SELECT 1 FROM payments p WHERE p.item_id=items.id AND p.kind='balance' AND p.status='unpaid')
		`); err != nil {
			return fmt.Errorf("normalize full paid status: %w", err)
		}
		version = 2
	}
	if version < 3 {
		// 1.2.2 defaults to the built-in capture. Upgrade the previous default
		// once; users can switch back in settings.
		if _, err := tx.Exec(`UPDATE settings SET value='custom' WHERE key='screenshot_mode' AND value='system'`); err != nil {
			return fmt.Errorf("set screenshot mode default: %w", err)
		}
		version = 3
	}
	if version < 4 {
		// 1.2.5 merges "deposit paid" into "balance not recorded yet".
		if _, err := tx.Exec(`UPDATE items SET status='balance_missing' WHERE status='deposit_paid'`); err != nil {
			return fmt.Errorf("merge deposit paid status: %w", err)
		}
		version = 4
	}
	if version < 5 {
		// 1.2.6 adds the actual shipping date.
		hasColumn, err := tableHasColumn(tx, "items", "actual_ship_date")
		if err != nil {
			return fmt.Errorf("inspect items columns: %w", err)
		}
		if !hasColumn {
			if _, err := tx.Exec(`ALTER TABLE items ADD COLUMN actual_ship_date TEXT NOT NULL DEFAULT ''`); err != nil {
				return fmt.Errorf("add actual ship date: %w", err)
			}
		}
		version = 5
	}
	if version < 6 {
		// 1.2.9 adds the purchase type. Existing items stay preorders.
		hasColumn, err := tableHasColumn(tx, "items", "purchase_type")
		if err != nil {
			return fmt.Errorf("inspect items columns: %w", err)
		}
		if !hasColumn {
			if _, err := tx.Exec(`ALTER TABLE items ADD COLUMN purchase_type TEXT NOT NULL DEFAULT 'preorder'`); err != nil {
				return fmt.Errorf("add purchase type: %w", err)
			}
		}
		version = 6
	}
	if version < 7 {
		// 1.2.11 adds an explicit main image.
		hasColumn, err := tableHasColumn(tx, "images", "is_primary")
		if err != nil {
			return fmt.Errorf("inspect image columns: %w", err)
		}
		if !hasColumn {
			if _, err := tx.Exec(`ALTER TABLE images ADD COLUMN is_primary INTEGER NOT NULL DEFAULT 0`); err != nil {
				return fmt.Errorf("add image primary flag: %w", err)
			}
			// Keep the current cover image as the primary one.
			if _, err := tx.Exec(`
				UPDATE images SET is_primary=1
				WHERE id IN (
					SELECT i.id FROM images i
					WHERE i.id = (
						SELECT i2.id FROM images i2
						WHERE i2.item_id = i.item_id
						ORDER BY i2.sort, i2.id LIMIT 1
					)
				)`); err != nil {
				return fmt.Errorf("set initial primary images: %w", err)
			}
		}
		version = 7
	}
	if version < 8 {
		// 1.2.14 adds manual drag ordering.
		hasColumn, err := tableHasColumn(tx, "items", "sort_order")
		if err != nil {
			return fmt.Errorf("inspect item columns: %w", err)
		}
		if !hasColumn {
			if _, err := tx.Exec(`ALTER TABLE items ADD COLUMN sort_order INTEGER NOT NULL DEFAULT 0`); err != nil {
				return fmt.Errorf("add item sort order: %w", err)
			}
			rows, err := tx.Query(`SELECT id FROM items ORDER BY updated_at DESC, id DESC`)
			if err != nil {
				return fmt.Errorf("initialise item sort order: %w", err)
			}
			var ids []int64
			for rows.Next() {
				var id int64
				if err := rows.Scan(&id); err != nil {
					rows.Close()
					return fmt.Errorf("initialise item sort order: %w", err)
				}
				ids = append(ids, id)
			}
			if err := rows.Close(); err != nil {
				return fmt.Errorf("initialise item sort order: %w", err)
			}
			for index, id := range ids {
				if _, err := tx.Exec(`UPDATE items SET sort_order=? WHERE id=?`, index, id); err != nil {
					return fmt.Errorf("initialise item sort order: %w", err)
				}
			}
		}
		version = 8
	}
	if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", version)); err != nil {
		return err
	}
	return tx.Commit()
}

func tableHasColumn(tx *sql.Tx, table, column string) (bool, error) {
	rows, err := tx.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, ctype string
		var notNull, pk int
		var dflt any
		if err := rows.Scan(&cid, &name, &ctype, &notNull, &dflt, &pk); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}

func (s *Store) seed() error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	currencies := []struct {
		code, name, symbol string
		rate               float64
		base               int
	}{
		{"CNY", "人民币", "¥", 1, 1},
		{"JPY", "日元", "¥", 0.048, 0},
		{"USD", "美元", "$", 7.10, 0},
		{"HKD", "港币", "HK$", 0.91, 0},
		{"EUR", "欧元", "€", 7.75, 0},
		{"GBP", "英镑", "£", 9.05, 0},
		{"TWD", "新台币", "NT$", 0.22, 0},
	}
	for _, c := range currencies {
		if _, err := tx.Exec(
			`INSERT OR IGNORE INTO currencies(code, name, symbol, rate_to_cny, is_base) VALUES(?,?,?,?,?)`,
			c.code, c.name, c.symbol, c.rate, c.base,
		); err != nil {
			return err
		}
	}

	settings := map[string]string{
		"rate_mode":       "current",
		"screenshot_mode": "custom",
		"verbose_log":     "0",
		"lan_enabled":     "0",
		"lan_port":        "8787",
		"lan_token":       randomToken(3),
	}
	for k, v := range settings {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO settings(key, value) VALUES(?,?)`, k, v); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func randomToken(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "666888"
	}
	return strings.ToUpper(hex.EncodeToString(buf))
}

// RandomName returns a random hex filename stem.
func RandomName() string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}

// Now returns the local timestamp used across the database.
func Now() string { return time.Now().Format("2006-01-02 15:04:05") }

// Today returns the local date in YYYY-MM-DD.
func Today() string { return time.Now().Format("2006-01-02") }

// GetSetting returns a setting or its default value.
func (s *Store) GetSetting(key, def string) string {
	var v string
	if err := s.DB.QueryRow(`SELECT value FROM settings WHERE key=?`, key).Scan(&v); err != nil {
		return def
	}
	if v == "" {
		return def
	}
	return v
}

// SetSetting upserts a setting.
func (s *Store) SetSetting(key, value string) error {
	_, err := s.DB.Exec(`INSERT INTO settings(key, value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

// Settings returns the effective settings for the UI.
func (s *Store) Settings(version string) (model.Settings, error) {
	var st model.Settings
	st.RateMode = s.GetSetting("rate_mode", "current")
	st.ScreenshotMode = s.GetSetting("screenshot_mode", "custom")
	st.VerboseLog = s.GetSetting("verbose_log", "0") == "1"
	st.LANEnabled = s.GetSetting("lan_enabled", "0") == "1"
	st.LANPort = atoiDefault(s.GetSetting("lan_port", "8787"), 8787)
	st.LANToken = s.GetSetting("lan_token", "")
	st.DataDir = s.DataDir
	st.Version = version
	st.RatesUpdatedAt = s.GetSetting("rates_updated_at", "")
	st.LANURLs = []string{}
	return st, nil
}

func atoiDefault(s string, def int) int {
	var v int
	if _, err := fmt.Sscanf(s, "%d", &v); err != nil || v <= 0 || v > 65535 {
		return def
	}
	return v
}

// Backup creates a consistent copy of the database and prunes old copies.
func (s *Store) Backup(reason string) (string, error) {
	dir := filepath.Join(s.DataDir, "backups")
	name := fmt.Sprintf("%s-%s.db", reason, time.Now().Format("20060102-150405"))
	path := filepath.Join(dir, name)
	escaped := strings.ReplaceAll(path, "'", "''")
	if _, err := s.DB.Exec(fmt.Sprintf(`VACUUM INTO '%s'`, escaped)); err != nil {
		return "", err
	}
	s.pruneBackups(10)
	return name, nil
}

func (s *Store) pruneBackups(keep int) {
	dir := filepath.Join(s.DataDir, "backups")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type fileInfo struct {
		name string
		mod  time.Time
	}
	var files []fileInfo
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".db") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, fileInfo{e.Name(), info.ModTime()})
	}
	if len(files) <= keep {
		return
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.After(files[j].mod) })
	for _, f := range files[keep:] {
		_ = os.Remove(filepath.Join(dir, f.name))
	}
}

// ListBackups returns backup filenames, newest first.
func (s *Store) ListBackups() ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(s.DataDir, "backups"))
	if err != nil {
		return nil, err
	}
	type fileInfo struct {
		name string
		mod  time.Time
	}
	var files []fileInfo
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".db") {
			continue
		}
		if info, err := e.Info(); err == nil {
			files = append(files, fileInfo{e.Name(), info.ModTime()})
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.After(files[j].mod) })
	out := make([]string, 0, len(files))
	for _, f := range files {
		out = append(out, f.name)
	}
	return out, nil
}
