package service

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
	"time"

	"warungku/app/model"
	"warungku/app/repository"
	"warungku/helper"
	"warungku/middleware"

	"github.com/gofiber/fiber/v2"
)

type ReportService interface {
	DailyReport(c *fiber.Ctx) error
	MonthlyReport(c *fiber.Ctx) error
	TopProducts(c *fiber.Ctx) error
	CashierSummary(c *fiber.Ctx) error
	DynamicFinancialReport(c *fiber.Ctx) error
	DebtAgingReport(c *fiber.Ctx) error
	CashierPerformance(c *fiber.Ctx) error
	PaymentMethodAnalytics(c *fiber.Ctx) error
	InventoryValuation(c *fiber.Ctx) error
	OwnerDashboard(c *fiber.Ctx) error
	ExportCSV(c *fiber.Ctx) error
	ExportDebtsCSV(c *fiber.Ctx) error
	ExportExpensesCSV(c *fiber.Ctx) error
	ExportInventoryCSV(c *fiber.Ctx) error
	ExportPurchasesCSV(c *fiber.Ctx) error
}

type reportService struct {
	reportRepo repository.ReportRepository
}

func NewReportService(reportRepo repository.ReportRepository) ReportService {
	return &reportService{reportRepo: reportRepo}
}

func sanitizeCSVCell(value string) string {
	if value == "" {
		return ""
	}
	switch value[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + value
	default:
		return value
	}
}

func formatDecimal(value float64) string {
	return strconv.FormatFloat(value, 'f', 2, 64)
}

func ResolveExportDateRange(startDate, endDate, month, date string, now time.Time) (string, string, error) {
	date = strings.TrimSpace(date)
	month = strings.TrimSpace(month)
	startDate = strings.TrimSpace(startDate)
	endDate = strings.TrimSpace(endDate)

	if date != "" {
		if _, err := time.Parse("2006-01-02", date); err != nil {
			return "", "", fmt.Errorf("%w: format date harus YYYY-MM-DD", helper.ErrBadRequest)
		}
		return date, date, nil
	}

	if month != "" {
		parsedMonth, err := time.Parse("2006-01", month)
		if err != nil {
			return "", "", fmt.Errorf("%w: format month harus YYYY-MM", helper.ErrBadRequest)
		}
		firstDay := time.Date(parsedMonth.Year(), parsedMonth.Month(), 1, 0, 0, 0, 0, time.UTC)
		lastDay := firstDay.AddDate(0, 1, -1)
		return firstDay.Format("2006-01-02"), lastDay.Format("2006-01-02"), nil
	}

	if startDate != "" || endDate != "" {
		if startDate == "" {
			startDate = endDate
		}
		if endDate == "" {
			endDate = startDate
		}
		startParsed, err := time.Parse("2006-01-02", startDate)
		if err != nil {
			return "", "", fmt.Errorf("%w: format start_date harus YYYY-MM-DD", helper.ErrBadRequest)
		}
		endParsed, err := time.Parse("2006-01-02", endDate)
		if err != nil {
			return "", "", fmt.Errorf("%w: format end_date harus YYYY-MM-DD", helper.ErrBadRequest)
		}
		if startParsed.After(endParsed) {
			return "", "", fmt.Errorf("%w: start_date tidak boleh lebih besar dari end_date", helper.ErrBadRequest)
		}
		return startDate, endDate, nil
	}

	firstDay := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	return firstDay.Format("2006-01-02"), now.Format("2006-01-02"), nil
}

func BuildFinancialReportCSV(data *model.FinancialExportData, exportType string) ([]byte, error) {
	if data == nil {
		return nil, fmt.Errorf("%w: data laporan tidak tersedia", helper.ErrInternalServer)
	}

	mode := strings.ToLower(strings.TrimSpace(exportType))
	if mode == "" {
		mode = "full"
	}
	if mode != "full" && mode != "summary" && mode != "transactions" {
		return nil, fmt.Errorf("%w: parameter type harus full, summary, atau transactions", helper.ErrBadRequest)
	}

	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)

	if mode == "full" || mode == "summary" {
		if err := writer.Write([]string{"RINGKASAN LABA RUGI"}); err != nil {
			return nil, err
		}
		if err := writer.Write([]string{"Metrik", "Nilai"}); err != nil {
			return nil, err
		}
		summaryRows := [][]string{
			{"Periode", fmt.Sprintf("%s s/d %s", data.Summary.StartDate, data.Summary.EndDate)},
			{"Total Transaksi", strconv.Itoa(data.Summary.TotalTransactions)},
			{"Total Penjualan Kotor", formatDecimal(data.Summary.TotalSubtotal)},
			{"Total Diskon", formatDecimal(data.Summary.TotalDiscount)},
			{"Total Penjualan Bersih", formatDecimal(data.Summary.TotalGrossSales)},
			{"Total HPP", formatDecimal(data.Summary.TotalCOGS)},
			{"Laba Kotor", formatDecimal(data.Summary.GrossProfit)},
			{"Total Pengeluaran", formatDecimal(data.Summary.TotalExpenses)},
			{"Laba Bersih", formatDecimal(data.Summary.NetProfit)},
			{"Total Piutang Belum Lunas", formatDecimal(data.Summary.TotalUnpaidDebt)},
			{"Total Piutang Jatuh Tempo", formatDecimal(data.Summary.TotalOverdueDebt)},
		}
		for _, row := range summaryRows {
			if err := writer.Write(row); err != nil {
				return nil, err
			}
		}
	}

	if mode == "full" {
		if err := writer.Write([]string{}); err != nil {
			return nil, err
		}
	}

	if mode == "full" || mode == "transactions" {
		if err := writer.Write([]string{"RINGKASAN TRANSAKSI"}); err != nil {
			return nil, err
		}
		headers := []string{
			"No Invoice",
			"Tanggal",
			"Kasir",
			"Pelanggan",
			"Metode Pembayaran",
			"Rincian Pembayaran",
			"Status",
			"Subtotal",
			"Diskon",
			"Total",
			"Dibayar",
			"HPP",
			"Laba Kotor",
			"Catatan",
		}
		if err := writer.Write(headers); err != nil {
			return nil, err
		}

		for _, tx := range data.Transactions {
			paymentDetails := tx.PaymentDetails
			if paymentDetails == "" && tx.PaidAmount > 0 {
				paymentDetails = fmt.Sprintf("%s:%s", tx.PaymentMethod, formatDecimal(tx.PaidAmount))
			}
			row := []string{
				sanitizeCSVCell(tx.InvoiceNo),
				tx.CreatedAt.Format("2006-01-02 15:04:05"),
				sanitizeCSVCell(tx.CashierName),
				sanitizeCSVCell(tx.CustomerName),
				sanitizeCSVCell(tx.PaymentMethod),
				sanitizeCSVCell(paymentDetails),
				sanitizeCSVCell(tx.Status),
				formatDecimal(tx.Subtotal),
				formatDecimal(tx.Discount),
				formatDecimal(tx.Total),
				formatDecimal(tx.PaidAmount),
				formatDecimal(tx.COGS),
				formatDecimal(tx.GrossProfit),
				sanitizeCSVCell(tx.Note),
			}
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

func BuildDebtsReportCSV(debts []model.Debt) ([]byte, error) {
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)

	if err := writer.Write([]string{"LAPORAN PIUTANG / KASBON PELANGGAN"}); err != nil {
		return nil, err
	}

	headers := []string{
		"ID Utang",
		"No Invoice",
		"Pelanggan",
		"No Telepon",
		"Tanggal Transaksi",
		"Jatuh Tempo",
		"Status",
		"Lewat Jatuh Tempo",
		"Hari Terlambat",
		"Total Tagihan",
		"Sisa Utang",
	}
	if err := writer.Write(headers); err != nil {
		return nil, err
	}

	var totalRemaining float64
	for _, d := range debts {
		dueStr := ""
		if d.DueDate != nil {
			dueStr = *d.DueDate
		}
		overdueLabel := "tidak"
		if d.IsOverdue {
			overdueLabel = "ya"
		}
		if d.Status == "open" {
			totalRemaining += d.Remaining
		}
		row := []string{
			sanitizeCSVCell(d.ID),
			sanitizeCSVCell(d.InvoiceNo),
			sanitizeCSVCell(d.CustomerName),
			sanitizeCSVCell(d.CustomerPhone),
			d.CreatedAt.Format("2006-01-02 15:04:05"),
			dueStr,
			sanitizeCSVCell(d.Status),
			overdueLabel,
			strconv.Itoa(d.DaysOverdue),
			formatDecimal(d.Amount),
			formatDecimal(d.Remaining),
		}
		if err := writer.Write(row); err != nil {
			return nil, err
		}
	}

	if err := writer.Write([]string{}); err != nil {
		return nil, err
	}
	if err := writer.Write([]string{"Total Baris", strconv.Itoa(len(debts))}); err != nil {
		return nil, err
	}
	if err := writer.Write([]string{"Total Sisa Piutang Aktif", formatDecimal(totalRemaining)}); err != nil {
		return nil, err
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

func BuildExpensesReportCSV(expenses []model.Expense, startDate, endDate string) ([]byte, error) {
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)

	if err := writer.Write([]string{"LAPORAN PENGELUARAN OPERASIONAL"}); err != nil {
		return nil, err
	}
	if err := writer.Write([]string{"Periode", fmt.Sprintf("%s s/d %s", startDate, endDate)}); err != nil {
		return nil, err
	}
	if err := writer.Write([]string{}); err != nil {
		return nil, err
	}

	headers := []string{
		"ID Pengeluaran",
		"Tanggal",
		"Kategori",
		"Nominal",
		"Catatan",
	}
	if err := writer.Write(headers); err != nil {
		return nil, err
	}

	var totalAmount float64
	for _, e := range expenses {
		totalAmount += e.Amount
		row := []string{
			sanitizeCSVCell(e.ID),
			e.SpentAt.Format("2006-01-02 15:04:05"),
			sanitizeCSVCell(e.Category),
			formatDecimal(e.Amount),
			sanitizeCSVCell(e.Note),
		}
		if err := writer.Write(row); err != nil {
			return nil, err
		}
	}

	if err := writer.Write([]string{}); err != nil {
		return nil, err
	}
	if err := writer.Write([]string{"Total Transaksi Pengeluaran", strconv.Itoa(len(expenses))}); err != nil {
		return nil, err
	}
	if err := writer.Write([]string{"Total Pengeluaran", formatDecimal(totalAmount)}); err != nil {
		return nil, err
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

func (s *reportService) DailyReport(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	date := strings.TrimSpace(c.Query("date"))
	if date != "" {
		if _, err := time.Parse("2006-01-02", date); err != nil {
			return helper.TranslateError(c, fmt.Errorf("%w: format date harus YYYY-MM-DD", helper.ErrBadRequest))
		}
	}

	report, err := s.reportRepo.GetDailyReport(c.Context(), businessID, date)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	return c.JSON(helper.SuccessResponse(report))
}

func (s *reportService) MonthlyReport(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	month := strings.TrimSpace(c.Query("month"))
	if month != "" {
		if _, err := time.Parse("2006-01", month); err != nil {
			return helper.TranslateError(c, fmt.Errorf("%w: format month harus YYYY-MM", helper.ErrBadRequest))
		}
	}

	report, err := s.reportRepo.GetMonthlyReport(c.Context(), businessID, month)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	return c.JSON(helper.SuccessResponse(report))
}

func (s *reportService) TopProducts(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	limit := 5
	if rawLimit := strings.TrimSpace(c.Query("limit")); rawLimit != "" {
		parsedLimit, err := strconv.Atoi(rawLimit)
		if err != nil || parsedLimit <= 0 || parsedLimit > 100 {
			return helper.TranslateError(c, fmt.Errorf("%w: parameter limit harus antara 1 sampai 100", helper.ErrBadRequest))
		}
		limit = parsedLimit
	}

	list, err := s.reportRepo.GetTopProducts(c.Context(), businessID, limit)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	return c.JSON(helper.SuccessResponse(list))
}

func (s *reportService) CashierSummary(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	date := strings.TrimSpace(c.Query("date"))
	if date != "" {
		if _, err := time.Parse("2006-01-02", date); err != nil {
			return helper.TranslateError(c, fmt.Errorf("%w: format date harus YYYY-MM-DD", helper.ErrBadRequest))
		}
	}

	summary, err := s.reportRepo.GetCashierSummary(c.Context(), businessID, date)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	if summary.ByMethod == nil {
		summary.ByMethod = []model.PaymentMethodBreakdown{}
	}

	return c.JSON(helper.SuccessResponse(summary))
}

func (s *reportService) DynamicFinancialReport(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	startDate, endDate, err := ResolveExportDateRange(
		c.Query("start_date"),
		c.Query("end_date"),
		c.Query("month"),
		c.Query("date"),
		time.Now(),
	)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	report, err := s.reportRepo.GetDynamicFinancialReport(c.Context(), businessID, startDate, endDate)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	if report.ExpensesByCategory == nil {
		report.ExpensesByCategory = []model.ExpenseCategoryBreakdown{}
	}
	if report.DailyTrend == nil {
		report.DailyTrend = []model.DailyTrendItem{}
	}

	return c.JSON(helper.SuccessResponse(report))
}

func (s *reportService) ExportCSV(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	startDate, endDate, err := ResolveExportDateRange(
		c.Query("start_date"),
		c.Query("end_date"),
		c.Query("month"),
		c.Query("date"),
		time.Now(),
	)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	exportType := strings.ToLower(strings.TrimSpace(c.Query("type")))
	if exportType != "" && exportType != "full" && exportType != "summary" && exportType != "transactions" {
		return helper.TranslateError(c, fmt.Errorf("%w: parameter type harus full, summary, atau transactions", helper.ErrBadRequest))
	}

	data, err := s.reportRepo.GetFinancialExportData(c.Context(), businessID, startDate, endDate)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	csvBytes, err := BuildFinancialReportCSV(data, exportType)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	filename := fmt.Sprintf("laporan-keuangan-%s-to-%s.csv", startDate, endDate)
	c.Set("Content-Type", "text/csv; charset=utf-8")
	c.Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	c.Set("Cache-Control", "no-store")

	return c.Status(fiber.StatusOK).Send(csvBytes)
}

func (s *reportService) ExportDebtsCSV(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	filter, err := ParseDebtFilter(
		c.Query("status"),
		c.Query("customer_id"),
		c.Query("overdue"),
		c.Query("due_before"),
		c.Query("due_after"),
	)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	debts, err := s.reportRepo.GetDebtsForExport(c.Context(), businessID, filter)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	csvBytes, err := BuildDebtsReportCSV(debts)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	filename := fmt.Sprintf("laporan-piutang-%s.csv", time.Now().Format("2006-01-02"))
	if filter.OverdueOnly {
		filename = fmt.Sprintf("laporan-piutang-overdue-%s.csv", time.Now().Format("2006-01-02"))
	}
	c.Set("Content-Type", "text/csv; charset=utf-8")
	c.Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	c.Set("Cache-Control", "no-store")

	return c.Status(fiber.StatusOK).Send(csvBytes)
}

func (s *reportService) ExportExpensesCSV(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	startDate, endDate, err := ResolveExportDateRange(
		c.Query("start_date"),
		c.Query("end_date"),
		c.Query("month"),
		c.Query("date"),
		time.Now(),
	)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	category := strings.ToLower(strings.TrimSpace(c.Query("category")))
	if category != "" && !isValidExpenseCategory(category) {
		return helper.TranslateError(c, fmt.Errorf("%w: kategori pengeluaran harus bahan, listrik, gaji, sewa, atau lainnya", helper.ErrBadRequest))
	}

	expenses, err := s.reportRepo.GetExpensesForExport(c.Context(), businessID, startDate, endDate, category)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	csvBytes, err := BuildExpensesReportCSV(expenses, startDate, endDate)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	filename := fmt.Sprintf("laporan-pengeluaran-%s-to-%s.csv", startDate, endDate)
	c.Set("Content-Type", "text/csv; charset=utf-8")
	c.Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	c.Set("Cache-Control", "no-store")

	return c.Status(fiber.StatusOK).Send(csvBytes)
}

func (s *reportService) DebtAgingReport(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	report, err := s.reportRepo.GetDebtAgingReport(c.Context(), businessID)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	if report.TopDebtors == nil {
		report.TopDebtors = []model.TopDebtorItem{}
	}

	return c.JSON(helper.SuccessResponse(report))
}

func (s *reportService) CashierPerformance(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	startDate, endDate, err := ResolveExportDateRange(
		c.Query("start_date"),
		c.Query("end_date"),
		c.Query("month"),
		c.Query("date"),
		time.Now(),
	)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	report, err := s.reportRepo.GetCashierPerformance(c.Context(), businessID, startDate, endDate)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	if report.Cashiers == nil {
		report.Cashiers = []model.CashierPerformanceItem{}
	}

	return c.JSON(helper.SuccessResponse(report))
}

func (s *reportService) PaymentMethodAnalytics(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	startDate, endDate, err := ResolveExportDateRange(
		c.Query("start_date"),
		c.Query("end_date"),
		c.Query("month"),
		c.Query("date"),
		time.Now(),
	)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	report, err := s.reportRepo.GetPaymentMethodAnalytics(c.Context(), businessID, startDate, endDate)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	if report.Methods == nil {
		report.Methods = []model.PaymentMethodAnalyticsItem{}
	}

	return c.JSON(helper.SuccessResponse(report))
}

func BuildInventoryReportCSV(report *model.InventoryValuationResponse) ([]byte, error) {
	if report == nil {
		return nil, fmt.Errorf("%w: data inventaris tidak tersedia", helper.ErrInternalServer)
	}

	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)

	if err := writer.Write([]string{"RINGKASAN VALUASI INVENTARIS"}); err != nil {
		return nil, err
	}
	if err := writer.Write([]string{"Metrik", "Nilai"}); err != nil {
		return nil, err
	}
	summaryRows := [][]string{
		{"Total Produk Aktif", strconv.Itoa(report.TotalProducts)},
		{"Total Unit Stok Terlacak", formatDecimal(report.TotalTrackedUnits)},
		{"Total Nilai Modal Gudang", formatDecimal(report.TotalInventoryCost)},
		{"Total Potensi Nilai Jual", formatDecimal(report.TotalPotentialSales)},
		{"Potensi Margin", formatDecimal(report.PotentialMargin)},
		{"Produk Stok Menipis", strconv.Itoa(report.LowStockCount)},
		{"Produk Stok Habis", strconv.Itoa(report.OutOfStockCount)},
		{"Total Estimasi Kerugian Opname", formatDecimal(report.TotalOpnameLoss)},
	}
	for _, row := range summaryRows {
		if err := writer.Write(row); err != nil {
			return nil, err
		}
	}
	if err := writer.Write([]string{}); err != nil {
		return nil, err
	}
	if err := writer.Write([]string{"DAFTAR PRODUK & STOK"}); err != nil {
		return nil, err
	}
	headers := []string{
		"ID Produk",
		"Kategori",
		"Nama Produk",
		"SKU",
		"Satuan",
		"Stok",
		"Stok Min",
		"Harga Modal",
		"Harga Jual",
		"Nilai Modal",
		"Potensi Jual",
		"Stok Menipis",
	}
	if err := writer.Write(headers); err != nil {
		return nil, err
	}

	for _, item := range report.Items {
		lowLabel := "tidak"
		if item.IsLowStock {
			lowLabel = "ya"
		}
		row := []string{
			sanitizeCSVCell(item.ProductID),
			sanitizeCSVCell(item.CategoryName),
			sanitizeCSVCell(item.ProductName),
			sanitizeCSVCell(item.SKU),
			sanitizeCSVCell(item.Unit),
			formatDecimal(item.Stock),
			formatDecimal(item.MinStock),
			formatDecimal(item.CostPrice),
			formatDecimal(item.Price),
			formatDecimal(item.InventoryValue),
			formatDecimal(item.PotentialSales),
			lowLabel,
		}
		if err := writer.Write(row); err != nil {
			return nil, err
		}
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (s *reportService) InventoryValuation(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	report, err := s.reportRepo.GetInventoryValuation(c.Context(), businessID)
	if err != nil {
		return helper.TranslateError(c, err)
	}
	if report.Items == nil {
		report.Items = []model.InventoryValuationItem{}
	}

	return c.JSON(helper.SuccessResponse(report))
}

func (s *reportService) ExportInventoryCSV(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	report, err := s.reportRepo.GetInventoryValuation(c.Context(), businessID)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	csvBytes, err := BuildInventoryReportCSV(report)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	filename := fmt.Sprintf("laporan-inventaris-%s.csv", time.Now().Format("2006-01-02"))
	c.Set("Content-Type", "text/csv; charset=utf-8")
	c.Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	c.Set("Cache-Control", "no-store")

	return c.Status(fiber.StatusOK).Send(csvBytes)
}

func (s *reportService) OwnerDashboard(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	dashboard, err := s.reportRepo.GetOwnerDashboard(c.Context(), businessID)
	if err != nil {
		return helper.TranslateError(c, err)
	}
	if dashboard.TopProducts == nil {
		dashboard.TopProducts = []model.TopProductItem{}
	}

	return c.JSON(helper.SuccessResponse(dashboard))
}

func BuildPurchasesReportCSV(purchases []model.StockPurchase, startDate, endDate string) ([]byte, error) {
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)

	if err := writer.Write([]string{"LAPORAN PEMBELIAN / RESTOCK SUPPLIER"}); err != nil {
		return nil, err
	}
	if err := writer.Write([]string{"Periode", fmt.Sprintf("%s s/d %s", startDate, endDate)}); err != nil {
		return nil, err
	}
	if err := writer.Write([]string{}); err != nil {
		return nil, err
	}

	headers := []string{
		"ID Pembelian",
		"Tanggal",
		"Supplier",
		"Produk",
		"Qty",
		"Harga Beli",
		"Total Harga",
		"Catatan",
	}
	if err := writer.Write(headers); err != nil {
		return nil, err
	}

	var totalSpent float64
	var totalQty float64
	for _, p := range purchases {
		note := ""
		if p.Note != nil {
			note = *p.Note
		}
		totalSpent += p.TotalPrice
		totalQty += p.Qty
		row := []string{
			sanitizeCSVCell(p.ID),
			p.CreatedAt.Format("2006-01-02 15:04:05"),
			sanitizeCSVCell(p.SupplierName),
			sanitizeCSVCell(p.ProductName),
			formatDecimal(p.Qty),
			formatDecimal(p.PurchasePrice),
			formatDecimal(p.TotalPrice),
			sanitizeCSVCell(note),
		}
		if err := writer.Write(row); err != nil {
			return nil, err
		}
	}

	if err := writer.Write([]string{}); err != nil {
		return nil, err
	}
	if err := writer.Write([]string{"Total Transaksi Restock", strconv.Itoa(len(purchases))}); err != nil {
		return nil, err
	}
	if err := writer.Write([]string{"Total Qty Masuk", formatDecimal(totalQty)}); err != nil {
		return nil, err
	}
	if err := writer.Write([]string{"Total Belanja Modal", formatDecimal(totalSpent)}); err != nil {
		return nil, err
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (s *reportService) ExportPurchasesCSV(c *fiber.Ctx) error {
	businessID, ok := c.Locals(middleware.CtxBusinessID).(string)
	if !ok || businessID == "" {
		return helper.TranslateError(c, helper.ErrForbidden)
	}

	startDate, endDate, err := ResolveExportDateRange(
		c.Query("start_date"),
		c.Query("end_date"),
		c.Query("month"),
		c.Query("date"),
		time.Now(),
	)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	supplierID := strings.TrimSpace(c.Query("supplier_id"))
	purchases, err := s.reportRepo.GetPurchasesForExport(c.Context(), businessID, startDate, endDate, supplierID)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	csvBytes, err := BuildPurchasesReportCSV(purchases, startDate, endDate)
	if err != nil {
		return helper.TranslateError(c, err)
	}

	filename := fmt.Sprintf("laporan-pembelian-%s-to-%s.csv", startDate, endDate)
	c.Set("Content-Type", "text/csv; charset=utf-8")
	c.Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	c.Set("Cache-Control", "no-store")

	return c.Status(fiber.StatusOK).Send(csvBytes)
}
