package api

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"collectibles-manager/internal/model"
	"collectibles-manager/internal/store"
)

const maxImageBytes = 20 << 20

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("无效的 ID")
	}
	return id, nil
}

func (s *Server) handleListItems(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	priceMin, err := optionalFloat(q.Get("priceMin"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "最低价格式不正确")
		return
	}
	priceMax, err := optionalFloat(q.Get("priceMax"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "最高价格式不正确")
		return
	}
	if priceMin > 0 && priceMax > 0 && priceMin > priceMax {
		priceMin, priceMax = priceMax, priceMin
	}
	dateFrom := strings.TrimSpace(q.Get("dateFrom"))
	dateTo := strings.TrimSpace(q.Get("dateTo"))
	if err := validateDate(dateFrom); err != nil {
		writeError(w, http.StatusBadRequest, "开始日期格式应为 YYYY-MM-DD")
		return
	}
	if err := validateDate(dateTo); err != nil {
		writeError(w, http.StatusBadRequest, "结束日期格式应为 YYYY-MM-DD")
		return
	}
	filter := model.ItemFilter{
		Q:            q.Get("q"),
		Status:       q.Get("status"),
		Brand:        q.Get("brand"),
		IP:           q.Get("ip"),
		Category:     q.Get("category"),
		Scale:        q.Get("scale"),
		Channel:      q.Get("channel"),
		Tag:          strings.TrimSpace(q.Get("tag")),
		PurchaseType: q.Get("purchaseType"),
		PriceMin:     priceMin,
		PriceMax:     priceMax,
		DateField:    q.Get("dateField"),
		DateFrom:     dateFrom,
		DateTo:       dateTo,
		Sort:         q.Get("sort"),
	}
	items, err := s.Svc.ListItems(filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

func (s *Server) handleReorderItems(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []int64 `json:"ids"`
	}
	if err := readJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(req.IDs) == 0 {
		writeError(w, http.StatusBadRequest, "排序列表为空")
		return
	}
	if err := s.Svc.Store.ReorderItems(req.IDs); err == store.ErrNotFound {
		writeError(w, http.StatusNotFound, "收藏品不存在")
		return
	} else if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleBulkRename(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Field string `json:"field"`
		From  string `json:"from"`
		To    string `json:"to"`
	}
	if err := readJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	field := strings.ToLower(strings.TrimSpace(req.Field))
	from := strings.TrimSpace(req.From)
	to := strings.TrimSpace(req.To)
	if from == "" {
		writeError(w, http.StatusBadRequest, "请选择要修改的原值")
		return
	}
	switch field {
	case "ip", "brand", "category", "channel":
	case "tag":
		if strings.ContainsAny(from, ",，、") {
			writeError(w, http.StatusBadRequest, "原标签不能包含逗号")
			return
		}
		if strings.ContainsAny(to, ",，、") {
			writeError(w, http.StatusBadRequest, "新标签不能包含逗号")
			return
		}
	default:
		writeError(w, http.StatusBadRequest, "不支持的修改字段")
		return
	}
	updated, err := s.Svc.Store.BulkRename(field, from, to)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated": updated})
}

func (s *Server) handleGetItem(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	item, err := s.Svc.GetItem(id)
	if err == store.ErrNotFound {
		writeError(w, http.StatusNotFound, "收藏品不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleCreateItem(w http.ResponseWriter, r *http.Request) {
	var item model.Item
	if err := readJSON(w, r, &item); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.validateItem(&item); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	created, err := s.Svc.Store.CreateItem(&item)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	full, err := s.Svc.GetItem(created.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, full)
}

func (s *Server) handleUpdateItem(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var item model.Item
	if err := readJSON(w, r, &item); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	item.ID = id
	if err := s.validateItem(&item); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	updated, err := s.Svc.Store.UpdateItem(&item)
	if err == store.ErrNotFound {
		writeError(w, http.StatusNotFound, "收藏品不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	full, err := s.Svc.GetItem(updated.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, full)
}

func (s *Server) handleDeleteItem(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.Svc.Store.DeleteImageFiles(id)
	if err := s.Svc.Store.DeleteItem(id); err == store.ErrNotFound {
		writeError(w, http.StatusNotFound, "收藏品不存在")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) validateItem(item *model.Item) error {
	item.Name = strings.TrimSpace(item.Name)
	if item.Name == "" {
		return fmt.Errorf("名称不能为空")
	}
	if item.Qty <= 0 {
		item.Qty = 1
	}
	if item.OfficialPrice < 0 {
		return fmt.Errorf("官方价不能为负数")
	}
	if item.OfficialCurrency == "" {
		item.OfficialCurrency = "CNY"
	}
	item.OfficialCurrency = strings.ToUpper(item.OfficialCurrency)
	if _, err := s.Svc.Store.GetCurrency(item.OfficialCurrency); err != nil {
		return fmt.Errorf("未知币种：%s", item.OfficialCurrency)
	}
	item.Status = model.NormalizeStatus(item.Status)
	switch strings.ToLower(strings.TrimSpace(item.PurchaseType)) {
	case "", "preorder":
		item.PurchaseType = "preorder"
	case "instock":
		item.PurchaseType = "instock"
	default:
		return fmt.Errorf("购买类型无效")
	}
	item.IP = strings.TrimSpace(item.IP)
	item.Brand = strings.TrimSpace(item.Brand)
	item.Category = strings.TrimSpace(item.Category)
	item.Scale = strings.TrimSpace(item.Scale)
	item.Channel = strings.TrimSpace(item.Channel)
	item.OrderNo = strings.TrimSpace(item.OrderNo)
	item.Tags = strings.TrimSpace(item.Tags)
	if err := validateDate(item.PreorderDate); err != nil {
		return fmt.Errorf("下单日期格式应为 YYYY-MM-DD")
	}
	if err := validateDate(item.ReleaseDate); err != nil {
		return fmt.Errorf("发售日期格式应为 YYYY-MM-DD")
	}
	if err := validateDate(item.ActualShipDate); err != nil {
		return fmt.Errorf("实际出货日期格式应为 YYYY-MM-DD")
	}
	if err := validateDate(item.ArrivalDate); err != nil {
		return fmt.Errorf("到货日期格式应为 YYYY-MM-DD")
	}
	return nil
}

func (s *Server) handleCreatePayment(w http.ResponseWriter, r *http.Request) {
	itemID, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := s.Svc.Store.GetItem(itemID); err == store.ErrNotFound {
		writeError(w, http.StatusNotFound, "收藏品不存在")
		return
	}
	var p model.Payment
	if err := readJSON(w, r, &p); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	p.ItemID = itemID
	if err := s.preparePayment(&p); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	created, err := s.Svc.Store.CreatePayment(&p)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.touchItemStatus(itemID)
	enriched, err := s.Svc.GetItem(itemID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"payment": created, "item": enriched})
}

func (s *Server) handleUpdatePayment(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	existing, err := s.Svc.Store.GetPayment(id)
	if err == store.ErrNotFound {
		writeError(w, http.StatusNotFound, "款项不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var p model.Payment
	if err := readJSON(w, r, &p); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	p.ID = id
	p.ItemID = existing.ItemID
	if p.Currency == "" {
		p.Currency = existing.Currency
	}
	if p.RateSnapshot <= 0 {
		p.RateSnapshot = existing.RateSnapshot
	}
	if err := s.preparePayment(&p); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := s.Svc.Store.UpdatePayment(&p); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.touchItemStatus(existing.ItemID)
	enriched, err := s.Svc.GetItem(existing.ItemID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, enriched)
}

func (s *Server) handleDeletePayment(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	existing, err := s.Svc.Store.GetPayment(id)
	if err == store.ErrNotFound {
		writeError(w, http.StatusNotFound, "款项不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.Svc.Store.DeletePayment(id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	enriched, err := s.Svc.GetItem(existing.ItemID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, enriched)
}

func (s *Server) preparePayment(p *model.Payment) error {
	p.Kind = model.NormalizeKind(p.Kind)
	if p.Amount < 0 {
		return fmt.Errorf("金额不能为负数")
	}
	if p.Currency == "" {
		p.Currency = "CNY"
	}
	p.Currency = strings.ToUpper(strings.TrimSpace(p.Currency))
	currency, err := s.Svc.Store.GetCurrency(p.Currency)
	if err != nil {
		return fmt.Errorf("未知币种：%s", p.Currency)
	}
	if p.Status != "paid" {
		p.Status = "unpaid"
	}
	if p.RateSnapshot <= 0 {
		p.RateSnapshot = currency.RateToCNY
	}
	if p.RateSnapshot <= 0 {
		p.RateSnapshot = 1
	}
	if err := validateDate(p.DueDate); err != nil {
		return fmt.Errorf("应付日期格式应为 YYYY-MM-DD")
	}
	if err := validateDate(p.PaidDate); err != nil {
		return fmt.Errorf("实付日期格式应为 YYYY-MM-DD")
	}
	p.Label = strings.TrimSpace(p.Label)
	p.Note = strings.TrimSpace(p.Note)
	return nil
}

// touchItemStatus applies conservative status transitions after payment edits.
func (s *Server) touchItemStatus(itemID int64) {
	item, err := s.Svc.Store.GetItem(itemID)
	if err != nil {
		return
	}
	switch item.Status {
	case "arrived", "shipping", "sold", "cancelled":
		return
	}
	var anyDeposit, anyPaidDeposit, anyBalance, anyUnpaidBalance, anyPaidBalance bool
	for _, p := range item.Payments {
		if p.Kind == "deposit" && p.Amount > 0 {
			anyDeposit = true
			if p.Status == "paid" {
				anyPaidDeposit = true
			}
		}
		if p.Kind == "balance" {
			anyBalance = true
			if p.Status == "paid" {
				anyPaidBalance = true
			} else {
				anyUnpaidBalance = true
			}
		}
	}
	next := item.Status
	switch {
	case anyPaidBalance && !anyUnpaidBalance:
		if anyDeposit {
			next = "balance_paid"
		} else {
			next = "full_paid"
		}
	case anyUnpaidBalance:
		if anyDeposit {
			next = "balance_due"
		} else {
			next = "full_due"
		}
	case anyPaidDeposit && !anyBalance:
		next = "balance_missing"
	}
	if next != item.Status {
		item.Status = next
		if _, err := s.Svc.Store.UpdateItem(item); err != nil {
			s.Logger.Printf("update item status: %v", err)
		}
	}
}

func (s *Server) handleUploadImages(w http.ResponseWriter, r *http.Request) {
	itemID, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := s.Svc.Store.GetItem(itemID); err == store.ErrNotFound {
		writeError(w, http.StatusNotFound, "收藏品不存在")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 80<<20)
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "图片上传失败："+err.Error())
		return
	}
	files := r.MultipartForm.File["file"]
	if len(files) == 0 {
		writeError(w, http.StatusBadRequest, "没有选择图片")
		return
	}
	if len(files) > 12 {
		files = files[:12]
	}
	uploaded := make([]model.Image, 0, len(files))
	for _, header := range files {
		file, err := header.Open()
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		head := make([]byte, 512)
		n, _ := io.ReadFull(file, head)
		ext, ok := imageExtension(head[:n])
		if !ok {
			file.Close()
			writeError(w, http.StatusBadRequest, "仅支持 JPG / PNG / WebP / GIF 图片")
			return
		}
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			file.Close()
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		name := store.RandomName() + ext
		dst, err := os.Create(filepath.Join(s.Svc.Store.ImagesDir(), name))
		if err != nil {
			file.Close()
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		written, err := copyLimited(dst, file, maxImageBytes)
		dst.Close()
		file.Close()
		if err != nil {
			_ = os.Remove(filepath.Join(s.Svc.Store.ImagesDir(), name))
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if written == 0 {
			_ = os.Remove(filepath.Join(s.Svc.Store.ImagesDir(), name))
			continue
		}
		img, err := s.Svc.Store.AddImage(itemID, name)
		if err != nil {
			_ = os.Remove(filepath.Join(s.Svc.Store.ImagesDir(), name))
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		uploaded = append(uploaded, *img)
	}
	writeJSON(w, http.StatusCreated, map[string]any{"images": uploaded})
}

func (s *Server) handleDeleteImage(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := s.Svc.Store.DeleteImage(id); err == store.ErrNotFound {
		writeError(w, http.StatusNotFound, "图片不存在")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleSetPrimaryImage(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.Svc.Store.SetPrimaryImage(id); err == store.ErrNotFound {
		writeError(w, http.StatusNotFound, "图片不存在")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMedia(w http.ResponseWriter, r *http.Request) {
	name := filepath.Base(r.PathValue("name"))
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif":
	default:
		http.NotFound(w, r)
		return
	}
	path := filepath.Join(s.Svc.Store.ImagesDir(), name)
	if _, err := os.Stat(path); err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.ServeFile(w, r, path)
}

func imageExtension(head []byte) (string, bool) {
	switch http.DetectContentType(head) {
	case "image/jpeg":
		return ".jpg", true
	case "image/png":
		return ".png", true
	case "image/gif":
		return ".gif", true
	case "image/webp":
		return ".webp", true
	default:
		return "", false
	}
}

func validateDate(value string) error {
	if value == "" {
		return nil
	}
	_, err := time.Parse("2006-01-02", value)
	return err
}

func optionalFloat(value string) (float64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, nil
	}
	number, err := strconv.ParseFloat(value, 64)
	if err != nil || number < 0 {
		return 0, fmt.Errorf("invalid non-negative number")
	}
	return number, nil
}
