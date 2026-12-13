package store

import (
	"database/sql"
	"os"
	"path/filepath"

	"collectibles-manager/internal/model"
)

// ImagesDir is where uploaded images live.
func (s *Store) ImagesDir() string { return filepath.Join(s.DataDir, "images") }

// ListImages returns images of an item ordered by sort then id.
func (s *Store) ListImages(itemID int64) ([]model.Image, error) {
	rows, err := s.DB.Query(`SELECT id, item_id, filename, sort, is_primary FROM images WHERE item_id=? ORDER BY sort, id`, itemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.Image, 0)
	for rows.Next() {
		var img model.Image
		var primary int
		if err := rows.Scan(&img.ID, &img.ItemID, &img.Filename, &img.Sort, &primary); err != nil {
			return nil, err
		}
		img.IsPrimary = primary == 1
		img.URL = "/media/" + img.Filename
		out = append(out, img)
	}
	return out, rows.Err()
}

// AddImage records an uploaded file. The first image of an item becomes its
// primary image automatically.
func (s *Store) AddImage(itemID int64, filename string) (*model.Image, error) {
	var sort int
	_ = s.DB.QueryRow(`SELECT COALESCE(MAX(sort),0)+1 FROM images WHERE item_id=?`, itemID).Scan(&sort)
	primary := 0
	var count int
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM images WHERE item_id=?`, itemID).Scan(&count)
	if count == 0 {
		primary = 1
	}
	res, err := s.DB.Exec(`INSERT INTO images(item_id, filename, sort, is_primary, created_at) VALUES(?,?,?,?,?)`,
		itemID, filename, sort, primary, Now())
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &model.Image{ID: id, ItemID: itemID, Filename: filename, Sort: sort, IsPrimary: primary == 1, URL: "/media/" + filename}, nil
}

// SetPrimaryImage marks one image as the item's main image.
func (s *Store) SetPrimaryImage(id int64) error {
	var itemID int64
	err := s.DB.QueryRow(`SELECT item_id FROM images WHERE id=?`, id).Scan(&itemID)
	if err == sql.ErrNoRows {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE images SET is_primary=0 WHERE item_id=?`, itemID); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE images SET is_primary=1 WHERE id=?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteImage removes a row and its file, returning the filename. If the
// primary image is deleted, the next image becomes primary automatically.
func (s *Store) DeleteImage(id int64) (string, error) {
	var filename string
	var itemID int64
	var primary int
	err := s.DB.QueryRow(`SELECT item_id, filename, is_primary FROM images WHERE id=?`, id).
		Scan(&itemID, &filename, &primary)
	if err == sql.ErrNoRows {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}

	tx, err := s.DB.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM images WHERE id=?`, id); err != nil {
		return "", err
	}
	if primary == 1 {
		var nextID int64
		err := tx.QueryRow(`SELECT id FROM images WHERE item_id=? ORDER BY sort, id LIMIT 1`, itemID).Scan(&nextID)
		if err == nil {
			if _, err := tx.Exec(`UPDATE images SET is_primary=1 WHERE id=?`, nextID); err != nil {
				return "", err
			}
		} else if err != sql.ErrNoRows {
			return "", err
		}
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	_ = os.Remove(filepath.Join(s.ImagesDir(), filepath.Base(filename)))
	return filename, nil
}

// DeleteImageFiles removes the physical files of an item's images.
func (s *Store) DeleteImageFiles(itemID int64) {
	images, err := s.ListImages(itemID)
	if err != nil {
		return
	}
	for _, img := range images {
		_ = os.Remove(filepath.Join(s.ImagesDir(), filepath.Base(img.Filename)))
	}
}
