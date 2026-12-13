package api

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"collectibles-manager/internal/logging"
	"collectibles-manager/internal/model"
	"collectibles-manager/internal/service"
)

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	stats, err := s.Svc.Stats()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (s *Server) handleListCurrencies(w http.ResponseWriter, r *http.Request) {
	currencies, err := s.Svc.Store.ListCurrencies()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"currencies": currencies})
}

func (s *Server) handleUpsertCurrency(w http.ResponseWriter, r *http.Request) {
	var c model.Currency
	if err := readJSON(w, r, &c); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	c.Code = strings.ToUpper(strings.TrimSpace(c.Code))
	if len(c.Code) < 2 || len(c.Code) > 5 {
		writeError(w, http.StatusBadRequest, "币种代码应为 2-5 个字母")
		return
	}
	if c.Name == "" {
		c.Name = c.Code
	}
	if err := s.Svc.Store.UpsertCurrency(&c); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	currencies, err := s.Svc.Store.ListCurrencies()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"currencies": currencies})
}

func (s *Server) handleDeleteCurrency(w http.ResponseWriter, r *http.Request) {
	code := strings.ToUpper(r.PathValue("code"))
	if err := s.Svc.Store.DeleteCurrency(code); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	currencies, err := s.Svc.Store.ListCurrencies()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"currencies": currencies})
}

func (s *Server) handleRefreshRates(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	currencies, updatedAt, err := s.Svc.RefreshRates(ctx)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"currencies": currencies, "updatedAt": updatedAt})
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.Svc.Settings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	settings.LANError = s.LAN.Err()
	writeJSON(w, http.StatusOK, settings)
}

func (s *Server) handleSaveSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RateMode       string `json:"rateMode"`
		ScreenshotMode string `json:"screenshotMode"`
		VerboseLog     bool   `json:"verboseLog"`
		LANEnabled     bool   `json:"lanEnabled"`
		LANPort        int    `json:"lanPort"`
		LANToken       string `json:"lanToken"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	settings, err := s.Svc.SaveSettings(body.RateMode, body.ScreenshotMode, body.VerboseLog, body.LANEnabled, body.LANPort, body.LANToken)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.ApplyLAN()
	logging.SetVerbose(settings.VerboseLog)
	settings.LANError = s.LAN.Err()
	if settings.LANEnabled {
		settings.LANURLs = service.LocalURLs(settings.LANPort)
	}
	writeJSON(w, http.StatusOK, settings)
}

func (s *Server) handleBackup(w http.ResponseWriter, r *http.Request) {
	name, err := s.Svc.Store.Backup("manual")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "备份失败："+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"name": name})
}

func (s *Server) handleListBackups(w http.ResponseWriter, r *http.Request) {
	backups, err := s.Svc.Store.ListBackups()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"backups": backups})
}

func (s *Server) handleExportCSV(w http.ResponseWriter, r *http.Request) {
	items, err := s.Svc.ListItems(model.ItemFilter{Sort: "updated"})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	data, err := buildCSV(items)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	filename := "收藏品-" + time.Now().Format("20060102") + ".csv"
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition",
		fmt.Sprintf(`attachment; filename="collectibles.csv"; filename*=UTF-8''%s`, url.PathEscape(filename)))
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	_, _ = w.Write(data)
}

func (s *Server) handleExportFile(w http.ResponseWriter, r *http.Request) {
	items, err := s.Svc.ListItems(model.ItemFilter{Sort: "updated"})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	data, err := buildCSV(items)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	dir := filepath.Join(s.Svc.Store.DataDir, "exports")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	name := "收藏品-" + time.Now().Format("20060102-150405") + ".csv"
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": path, "name": name})
}

func buildCSV(items []model.Item) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("\ufeff")
	writer := csv.NewWriter(&buf)
	header := []string{
		"名称", "IP/系列", "厂商", "分类", "比例/尺寸", "数量", "状态", "购买类型",
		"购买渠道", "订单号", "下单日期", "预计发售", "实际出货日期", "到货日期",
		"官方价", "官方币种", "官方价折合人民币",
		"已付合计(CNY)", "待付合计(CNY)", "总成本(CNY)",
		"款项类型", "款项说明", "原币金额", "币种", "汇率快照", "折合人民币",
		"应付日期", "逾期起算日", "延期状态", "实付日期", "款项状态", "备注", "标签",
	}
	if err := writer.Write(header); err != nil {
		return nil, err
	}
	today := time.Now().Format("2006-01-02")
	for _, item := range items {
		base := []string{
			item.Name, item.IP, item.Brand, item.Category, item.Scale, strconv.Itoa(item.Qty),
			model.StatusLabel(item.Status), model.PurchaseTypeLabel(item.PurchaseType), item.Channel, item.OrderNo, item.PreorderDate,
			item.ReleaseDate, item.ActualShipDate, item.ArrivalDate,
			fmt.Sprintf("%.2f", item.OfficialPrice), item.OfficialCurrency, fmt.Sprintf("%.2f", item.Money.OfficialCNY),
			fmt.Sprintf("%.2f", item.Money.Paid), fmt.Sprintf("%.2f", item.Money.Unpaid), fmt.Sprintf("%.2f", item.Money.Total),
		}
		if len(item.Payments) == 0 {
			row := append(append([]string{}, base...),
				"", "", "", "", "", "", "", "", "", "", "", item.Note, item.Tags)
			if err := writer.Write(row); err != nil {
				return nil, err
			}
			continue
		}
		for _, p := range item.Payments {
			delayStatus := ""
			if p.Status != "paid" {
				switch {
				case p.Delayed && p.DateMissing:
					delayStatus = "未设实际出货日期"
				case p.Delayed:
					delayStatus = "延期至 " + p.EffectiveDue
				case p.EffectiveDue != "" && p.EffectiveDue < today:
					delayStatus = "逾期"
				}
			}
			row := append(append([]string{}, base...),
				model.KindLabel(p.Kind), p.Label, fmt.Sprintf("%.2f", p.Amount), p.Currency,
				fmt.Sprintf("%.6f", p.RateSnapshot), fmt.Sprintf("%.2f", p.AmountCNY),
				p.DueDate, p.EffectiveDue, delayStatus, p.PaidDate,
				map[string]string{"paid": "已付", "unpaid": "未付"}[p.Status],
				p.Note, item.Tags,
			)
			if err := writer.Write(row); err != nil {
				return nil, err
			}
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
