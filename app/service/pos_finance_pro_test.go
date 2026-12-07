package service_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"warungku/app/model"
	"warungku/app/service"
	"warungku/config"
	"warungku/helper"
	"warungku/route"

	"github.com/gofiber/fiber/v2"
)

type fakeTransactionRepo struct {
	transactions map[string]*model.Transaction
	debts        []model.Debt
	counter      int
}

func newFakeTransactionRepo() *fakeTransactionRepo {
	return &fakeTransactionRepo{
		transactions: make(map[string]*model.Transaction),
	}
}

func (f *fakeTransactionRepo) CreateTransactionAtomic(_ context.Context, t *model.Transaction, dueDate *string) error {
	f.counter++
	t.ID = fmt.Sprintf("tx-%03d", f.counter)
	t.InvoiceNo = fmt.Sprintf("INV-TEST-%03d", f.counter)
	t.CreatedAt = time.Date(2026, 4, 15, 10, 0, 0, 0, time.UTC)

	var subtotal float64
	for i := range t.Items {
		t.Items[i].ID = fmt.Sprintf("item-%d-%d", f.counter, i+1)
		t.Items[i].TransactionID = t.ID
		t.Items[i].ProductName = "Produk Test"
		t.Items[i].Price = 50000
		t.Items[i].CostPrice = 35000
		t.Items[i].Subtotal = t.Items[i].Price * t.Items[i].Qty
		subtotal += t.Items[i].Subtotal
	}

	t.Subtotal = subtotal
	t.Total = subtotal - t.Discount
	if t.Total < 0 {
		t.Total = 0
	}
	if t.PaidAmount > t.Total {
		t.ChangeAmount = t.PaidAmount - t.Total
	} else {
		t.ChangeAmount = 0
	}
	if t.PaidAmount >= t.Total {
		t.Status = "paid"
	} else if t.PaidAmount > 0 {
		t.Status = "partial"
	} else {
		t.Status = "debt"
	}

	if t.PaidAmount < t.Total {
		if t.CustomerID == nil || *t.CustomerID == "" {
			return fmt.Errorf("%w: pelanggan wajib dipilih jika pembayaran berstatus utang atau sebagian", helper.ErrBadRequest)
		}
		f.debts = append(f.debts, model.Debt{
			ID:            fmt.Sprintf("debt-%03d", f.counter),
			BusinessID:    t.BusinessID,
			CustomerID:    *t.CustomerID,
			TransactionID: t.ID,
			Amount:        t.Total,
			Remaining:     t.Total - t.PaidAmount,
			DueDate:       dueDate,
			Status:        "open",
			CreatedAt:     t.CreatedAt,
		})
	}

	for i := range t.Payments {
		t.Payments[i].ID = fmt.Sprintf("pay-%d-%d", f.counter, i+1)
		t.Payments[i].TransactionID = t.ID
		t.Payments[i].PaidAt = t.CreatedAt
	}

	copied := *t
	f.transactions[t.ID] = &copied
	return nil
}

func (f *fakeTransactionRepo) FindAll(_ context.Context, businessID string, filter model.TransactionFilter) (*model.TransactionListResult, error) {
	var matched []model.Transaction
	for _, t := range f.transactions {
		if t.BusinessID != businessID {
			continue
		}
		if filter.Status != "" && t.Status != filter.Status {
			continue
		}
		if filter.PaymentMethod != "" && t.PaymentMethod != filter.PaymentMethod {
			continue
		}
		if filter.Search != "" && !strings.Contains(strings.ToLower(t.InvoiceNo), strings.ToLower(filter.Search)) {
			continue
		}
		if filter.CustomerID != "" && (t.CustomerID == nil || *t.CustomerID != filter.CustomerID) {
			continue
		}
		matched = append(matched, *t)
	}

	page := filter.Page
	if page <= 0 {
		page = 1
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	total := len(matched)
	start := (page - 1) * limit
	if start > total {
		start = total
	}
	end := start + limit
	if end > total {
		end = total
	}

	return &model.TransactionListResult{
		Transactions: matched[start:end],
		TotalCount:   total,
		Page:         page,
		Limit:        limit,
	}, nil
}

func (f *fakeTransactionRepo) FindByID(_ context.Context, businessID, id string) (*model.Transaction, error) {
	t, ok := f.transactions[id]
	if !ok || t.BusinessID != businessID {
		return nil, helper.ErrNotFound
	}
	copied := *t
	return &copied, nil
}

func (f *fakeTransactionRepo) GetReceipt(_ context.Context, businessID, id string) (*model.TransactionReceipt, error) {
	t, ok := f.transactions[id]
	if !ok || t.BusinessID != businessID {
		return nil, helper.ErrNotFound
	}
	return &model.TransactionReceipt{
		BusinessName:    "Warung Maju",
		BusinessAddress: "Jl. Airlangga No. 1",
		BusinessPhone:   "08123456789",
		TransactionID:   t.ID,
		InvoiceNo:       t.InvoiceNo,
		CreatedAt:       t.CreatedAt,
		CashierName:     "Kasir Uji",
		Items:           t.Items,
		Subtotal:        t.Subtotal,
		Discount:        t.Discount,
		Total:           t.Total,
		PaidAmount:      t.PaidAmount,
		ChangeAmount:    t.ChangeAmount,
		PaymentMethod:   t.PaymentMethod,
		Payments:        t.Payments,
		Status:          t.Status,
		Note:            t.Note,
	}, nil
}

func (f *fakeTransactionRepo) FindPaymentsByTransactionID(_ context.Context, businessID, transactionID string) ([]model.TransactionPayment, error) {
	t, ok := f.transactions[transactionID]
	if !ok || t.BusinessID != businessID {
		return nil, helper.ErrNotFound
	}
	return t.Payments, nil
}

func (f *fakeTransactionRepo) VoidTransaction(_ context.Context, businessID, id string, _ string) error {
	t, ok := f.transactions[id]
	if !ok || t.BusinessID != businessID {
		return helper.ErrNotFound
	}
	if t.Status == "void" {
		return fmt.Errorf("%w: transaksi sudah dibatalkan sebelumnya", helper.ErrBadRequest)
	}
	t.Status = "void"
	return nil
}

type fakeDebtRepo struct {
	debts  map[string]*model.Debt
	txRepo *fakeTransactionRepo
	now    time.Time
}

func newFakeDebtRepo(now time.Time, txRepo *fakeTransactionRepo) *fakeDebtRepo {
	return &fakeDebtRepo{
		debts:  make(map[string]*model.Debt),
		txRepo: txRepo,
		now:    now,
	}
}

func (f *fakeDebtRepo) hydrate(d *model.Debt) model.Debt {
	copied := *d
	copied.IsOverdue, copied.DaysOverdue = service.ComputeDebtOverdueStatus(copied.Status, copied.DueDate, f.now)
	return copied
}

func (f *fakeDebtRepo) FindAll(_ context.Context, businessID string, filter model.DebtFilter) ([]model.Debt, error) {
	var result []model.Debt
	for _, d := range f.debts {
		if d.BusinessID != businessID {
			continue
		}
		hydrated := f.hydrate(d)
		if filter.Status != "" && hydrated.Status != filter.Status {
			continue
		}
		if filter.CustomerID != "" && hydrated.CustomerID != filter.CustomerID {
			continue
		}
		if filter.OverdueOnly && !hydrated.IsOverdue {
			continue
		}
		if filter.DueBefore != "" {
			if hydrated.DueDate == nil || *hydrated.DueDate > filter.DueBefore {
				continue
			}
		}
		if filter.DueAfter != "" {
			if hydrated.DueDate == nil || *hydrated.DueDate < filter.DueAfter {
				continue
			}
		}
		result = append(result, hydrated)
	}
	return result, nil
}

func (f *fakeDebtRepo) FindOverdue(ctx context.Context, businessID string) ([]model.Debt, error) {
	return f.FindAll(ctx, businessID, model.DebtFilter{OverdueOnly: true})
}

func (f *fakeDebtRepo) GetSummary(_ context.Context, businessID string, dueWithinDays int) (*model.DebtSummary, error) {
	summary := &model.DebtSummary{
		DueWithinDays:    dueWithinDays,
		UpcomingDueDebts: []model.Debt{},
	}
	todayStr := f.now.Format("2006-01-02")
	limitStr := f.now.AddDate(0, 0, dueWithinDays).Format("2006-01-02")
	overdueCustomers := make(map[string]struct{})

	for _, d := range f.debts {
		if d.BusinessID != businessID || d.Status != "open" {
			continue
		}
		hydrated := f.hydrate(d)
		summary.TotalOpenCount++
		summary.TotalRemainingAmount += hydrated.Remaining
		if hydrated.IsOverdue {
			summary.OverdueCount++
			summary.TotalOverdueAmount += hydrated.Remaining
			overdueCustomers[hydrated.CustomerID] = struct{}{}
		}
		if hydrated.DueDate != nil && *hydrated.DueDate >= todayStr && *hydrated.DueDate <= limitStr {
			summary.UpcomingDueCount++
			summary.TotalUpcomingDueAmount += hydrated.Remaining
			summary.UpcomingDueDebts = append(summary.UpcomingDueDebts, hydrated)
		}
	}
	summary.OverdueCustomersCount = len(overdueCustomers)
	return summary, nil
}

func (f *fakeDebtRepo) FindByID(_ context.Context, businessID, id string) (*model.Debt, error) {
	d, ok := f.debts[id]
	if !ok || d.BusinessID != businessID {
		return nil, helper.ErrNotFound
	}
	hydrated := f.hydrate(d)
	return &hydrated, nil
}

func (f *fakeDebtRepo) UpdateDueDate(_ context.Context, businessID, id string, dueDate *string) (*model.Debt, error) {
	d, ok := f.debts[id]
	if !ok || d.BusinessID != businessID {
		return nil, helper.ErrNotFound
	}
	if d.Status != "open" {
		return nil, fmt.Errorf("%w: tanggal jatuh tempo hanya dapat diubah untuk utang yang masih terbuka", helper.ErrBadRequest)
	}
	d.DueDate = dueDate
	hydrated := f.hydrate(d)
	return &hydrated, nil
}

func (f *fakeDebtRepo) PayDebt(_ context.Context, businessID, debtID string, payment *model.DebtPayment) error {
	d, ok := f.debts[debtID]
	if !ok || d.BusinessID != businessID {
		return helper.ErrNotFound
	}
	if d.Status != "open" {
		return fmt.Errorf("%w: utang tidak dalam status terbuka", helper.ErrBadRequest)
	}
	if payment.Amount > d.Remaining {
		return fmt.Errorf("%w: nominal melebihi sisa utang", helper.ErrBadRequest)
	}
	payment.ID = "dp-001"
	payment.DebtID = debtID
	payment.PaidAt = f.now
	d.Remaining -= payment.Amount
	if d.Remaining <= 0 {
		d.Remaining = 0
		d.Status = "paid"
	}
	d.Payments = append(d.Payments, *payment)

	if f.txRepo != nil {
		if tx, exists := f.txRepo.transactions[d.TransactionID]; exists && tx.Status != "void" {
			tx.PaidAmount += payment.Amount
			if d.Status == "paid" || tx.PaidAmount >= tx.Total {
				tx.Status = "paid"
			} else if tx.PaidAmount > 0 {
				tx.Status = "partial"
			}
		}
	}
	return nil
}

type fakeExpenseRepo struct {
	expenses map[string]*model.Expense
	counter  int
}

func newFakeExpenseRepo() *fakeExpenseRepo {
	return &fakeExpenseRepo{
		expenses: make(map[string]*model.Expense),
	}
}

func (f *fakeExpenseRepo) Create(_ context.Context, e *model.Expense) error {
	f.counter++
	e.ID = fmt.Sprintf("exp-%03d", f.counter)
	e.CreatedAt = time.Date(2026, 4, 20, 10, 0, 0, 0, time.UTC)
	copied := *e
	f.expenses[e.ID] = &copied
	return nil
}

func (f *fakeExpenseRepo) FindAll(_ context.Context, businessID string, filter model.ExpenseFilter) ([]model.Expense, error) {
	var list []model.Expense
	for _, e := range f.expenses {
		if e.BusinessID != businessID {
			continue
		}
		if filter.Category != "" && e.Category != filter.Category {
			continue
		}
		list = append(list, *e)
	}
	return list, nil
}

func (f *fakeExpenseRepo) FindByID(_ context.Context, businessID, id string) (*model.Expense, error) {
	e, ok := f.expenses[id]
	if !ok || e.BusinessID != businessID {
		return nil, helper.ErrNotFound
	}
	copied := *e
	return &copied, nil
}

func (f *fakeExpenseRepo) Update(_ context.Context, e *model.Expense) error {
	existing, ok := f.expenses[e.ID]
	if !ok || existing.BusinessID != e.BusinessID {
		return helper.ErrNotFound
	}
	e.CreatedBy = existing.CreatedBy
	e.CreatedAt = existing.CreatedAt
	copied := *e
	f.expenses[e.ID] = &copied
	return nil
}

func (f *fakeExpenseRepo) Delete(_ context.Context, businessID, id string) error {
	existing, ok := f.expenses[id]
	if !ok || existing.BusinessID != businessID {
		return helper.ErrNotFound
	}
	delete(f.expenses, id)
	return nil
}

type fakeCustomerRepo struct {
	customers map[string]*model.Customer
	counter   int
}

func newFakeCustomerRepo() *fakeCustomerRepo {
	return &fakeCustomerRepo{
		customers: make(map[string]*model.Customer),
	}
}

func (f *fakeCustomerRepo) Create(_ context.Context, c *model.Customer) error {
	f.counter++
	c.ID = fmt.Sprintf("cust-%03d", f.counter)
	c.CreatedAt = time.Date(2026, 4, 20, 10, 0, 0, 0, time.UTC)
	copied := *c
	f.customers[c.ID] = &copied
	return nil
}

func (f *fakeCustomerRepo) FindAll(_ context.Context, businessID, search string) ([]model.Customer, error) {
	var list []model.Customer
	for _, c := range f.customers {
		if c.BusinessID != businessID {
			continue
		}
		if search != "" {
			matchName := strings.Contains(strings.ToLower(c.Name), strings.ToLower(search))
			matchPhone := c.Phone != nil && strings.Contains(strings.ToLower(*c.Phone), strings.ToLower(search))
			if !matchName && !matchPhone {
				continue
			}
		}
		list = append(list, *c)
	}
	return list, nil
}

func (f *fakeCustomerRepo) FindByID(_ context.Context, businessID, id string) (*model.Customer, error) {
	c, ok := f.customers[id]
	if !ok || c.BusinessID != businessID {
		return nil, helper.ErrNotFound
	}
	copied := *c
	return &copied, nil
}

func (f *fakeCustomerRepo) Update(_ context.Context, c *model.Customer) error {
	existing, ok := f.customers[c.ID]
	if !ok || existing.BusinessID != c.BusinessID {
		return helper.ErrNotFound
	}
	c.CreatedAt = existing.CreatedAt
	copied := *c
	f.customers[c.ID] = &copied
	return nil
}

func (f *fakeCustomerRepo) GetSummary(_ context.Context, businessID, id string) (*model.CustomerSummary, error) {
	c, ok := f.customers[id]
	if !ok || c.BusinessID != businessID {
		return nil, helper.ErrNotFound
	}
	return &model.CustomerSummary{
		Customer:           *c,
		TotalTransactions:  3,
		TotalSpent:         250000,
		OpenDebtsCount:     1,
		TotalRemainingDebt: 60000,
		OverdueDebtsCount:  1,
		TotalOverdueDebt:   60000,
		RecentTransactions: []model.Transaction{},
		ActiveDebts:        []model.Debt{},
	}, nil
}

type fakeReportRepo struct {
	exportData     *model.FinancialExportData
	cashierSummary *model.CashierSummaryResponse
	dynamicReport  *model.DynamicFinancialReportResponse
	debts          []model.Debt
	expenses       []model.Expense
}

func (f *fakeReportRepo) GetDailyReport(_ context.Context, _, date string) (*model.DailyReportResponse, error) {
	return &model.DailyReportResponse{Date: date}, nil
}

func (f *fakeReportRepo) GetMonthlyReport(_ context.Context, _, month string) (*model.MonthlyReportResponse, error) {
	return &model.MonthlyReportResponse{Month: month}, nil
}

func (f *fakeReportRepo) GetTopProducts(_ context.Context, _ string, _ int) ([]model.TopProductItem, error) {
	return []model.TopProductItem{}, nil
}

func (f *fakeReportRepo) GetCashierSummary(_ context.Context, _, date string) (*model.CashierSummaryResponse, error) {
	copied := *f.cashierSummary
	if date != "" {
		copied.Date = date
	}
	return &copied, nil
}

func (f *fakeReportRepo) GetDynamicFinancialReport(_ context.Context, _, startDate, endDate string) (*model.DynamicFinancialReportResponse, error) {
	copied := *f.dynamicReport
	copied.Summary.StartDate = startDate
	copied.Summary.EndDate = endDate
	return &copied, nil
}

func (f *fakeReportRepo) GetFinancialExportData(_ context.Context, _, startDate, endDate string) (*model.FinancialExportData, error) {
	copied := *f.exportData
	copied.Summary.StartDate = startDate
	copied.Summary.EndDate = endDate
	return &copied, nil
}

func (f *fakeReportRepo) GetDebtsForExport(_ context.Context, _ string, _ model.DebtFilter) ([]model.Debt, error) {
	return f.debts, nil
}

func (f *fakeReportRepo) GetExpensesForExport(_ context.Context, _, _, _, _ string) ([]model.Expense, error) {
	return f.expenses, nil
}

func TestNormalizeAndValidateTransactionPayments(t *testing.T) {
	method, paid, payments, err := service.NormalizeAndValidateTransactionPayments(model.CreateTransactionRequest{
		Payments: []model.PaymentItemRequest{
			{Method: " Cash ", Amount: 50000},
			{Method: "QRIS", Amount: 50000, ReferenceNo: "QR-001"},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if method != "split" {
		t.Errorf("expected split payment method, got %q", method)
	}
	if paid != 100000 {
		t.Errorf("expected paid 100000, got %.2f", paid)
	}
	if len(payments) != 2 {
		t.Fatalf("expected 2 payments, got %d", len(payments))
	}
	if payments[0].Method != "cash" || payments[1].Method != "qris" {
		t.Errorf("unexpected normalized methods: %+v", payments)
	}

	singleMethod, singlePaid, singlePayments, err := service.NormalizeAndValidateTransactionPayments(model.CreateTransactionRequest{
		Payments: []model.PaymentItemRequest{
			{Method: "transfer", Amount: 75000},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error for single item payments array: %v", err)
	}
	if singleMethod != "transfer" || singlePaid != 75000 || len(singlePayments) != 1 {
		t.Errorf("unexpected single payment result: method=%s paid=%.2f len=%d", singleMethod, singlePaid, len(singlePayments))
	}

	errorCases := []struct {
		name string
		req  model.CreateTransactionRequest
	}{
		{
			name: "mismatched paid_amount",
			req: model.CreateTransactionRequest{
				PaidAmount: 90000,
				Payments: []model.PaymentItemRequest{
					{Method: "cash", Amount: 50000},
					{Method: "qris", Amount: 50000},
				},
			},
		},
		{
			name: "invalid method in split payments",
			req: model.CreateTransactionRequest{
				Payments: []model.PaymentItemRequest{
					{Method: "debt", Amount: 50000},
				},
			},
		},
		{
			name: "zero amount in split payments",
			req: model.CreateTransactionRequest{
				Payments: []model.PaymentItemRequest{
					{Method: "cash", Amount: 0},
				},
			},
		},
		{
			name: "split method without payments array",
			req: model.CreateTransactionRequest{
				PaymentMethod: "split",
				PaidAmount:    50000,
			},
		},
		{
			name: "negative discount",
			req: model.CreateTransactionRequest{
				Discount:      -1000,
				PaymentMethod: "cash",
				PaidAmount:    10000,
			},
		},
	}

	for _, tc := range errorCases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, _, err := service.NormalizeAndValidateTransactionPayments(tc.req)
			if !errors.Is(err, helper.ErrBadRequest) {
				t.Errorf("expected ErrBadRequest, got %v", err)
			}
		})
	}
}

func TestValidateExpenseAndTransactionFilters(t *testing.T) {
	validDate := "2026-04-15"
	req := model.CreateExpenseRequest{
		Category: "  Listrik ",
		Amount:   120000,
		Note:     " Token listrik ",
		SpentAt:  &validDate,
	}
	spentTime, err := service.ValidateExpenseRequest(&req, true)
	if err != nil {
		t.Fatalf("unexpected expense validation error: %v", err)
	}
	if req.Category != "listrik" || req.Note != "Token listrik" || spentTime.Format("2006-01-02") != "2026-04-15" {
		t.Errorf("unexpected normalized expense request: %+v %v", req, spentTime)
	}

	badCat := model.CreateExpenseRequest{Category: "hiburan", Amount: 50000}
	if _, err := service.ValidateExpenseRequest(&badCat, true); !errors.Is(err, helper.ErrBadRequest) {
		t.Errorf("expected ErrBadRequest for invalid expense category, got %v", err)
	}

	badDate := "15-04-2026"
	badDateReq := model.CreateExpenseRequest{Category: "bahan", Amount: 50000, SpentAt: &badDate}
	if _, err := service.ValidateExpenseRequest(&badDateReq, true); !errors.Is(err, helper.ErrBadRequest) {
		t.Errorf("expected ErrBadRequest for invalid spent_at format, got %v", err)
	}

	txFilter, err := service.ParseTransactionFilter("paid", "", "2026-04-01", "2026-04-30", "split", "INV-001", "cust-1", "cashier-1", "2", "20")
	if err != nil {
		t.Fatalf("unexpected transaction filter error: %v", err)
	}
	if txFilter.Page != 2 || txFilter.Limit != 20 || txFilter.Search != "INV-001" {
		t.Errorf("unexpected parsed tx filter: %+v", txFilter)
	}
	if _, err := service.ParseTransactionFilter("", "", "2026-05-01", "2026-04-01", "", "", "", "", "", ""); !errors.Is(err, helper.ErrBadRequest) {
		t.Errorf("expected ErrBadRequest for inverted tx date range, got %v", err)
	}
}

func TestDebtOverdueCalculationAndFilter(t *testing.T) {
	now := time.Date(2026, 4, 20, 14, 30, 0, 0, time.UTC)
	pastDue := "2026-04-15"
	todayDue := "2026-04-20"
	futureDue := "2026-04-25"

	overdue, days := service.ComputeDebtOverdueStatus("open", &pastDue, now)
	if !overdue || days != 5 {
		t.Errorf("expected overdue=true days=5, got overdue=%v days=%d", overdue, days)
	}

	overdue, days = service.ComputeDebtOverdueStatus("open", &todayDue, now)
	if overdue || days != 0 {
		t.Errorf("expected today due not overdue, got overdue=%v days=%d", overdue, days)
	}

	overdue, days = service.ComputeDebtOverdueStatus("open", &futureDue, now)
	if overdue || days != 0 {
		t.Errorf("expected future due not overdue, got overdue=%v days=%d", overdue, days)
	}

	overdue, days = service.ComputeDebtOverdueStatus("paid", &pastDue, now)
	if overdue || days != 0 {
		t.Errorf("expected paid debt not overdue, got overdue=%v days=%d", overdue, days)
	}

	filter, err := service.ParseDebtFilter("open", "cust-1", "true", "2026-04-30", "2026-04-01")
	if err != nil {
		t.Fatalf("unexpected filter error: %v", err)
	}
	if !filter.OverdueOnly || filter.Status != "open" || filter.CustomerID != "cust-1" {
		t.Errorf("unexpected parsed filter: %+v", filter)
	}

	if _, err := service.ParseDebtFilter("open", "", "notabool", "", ""); !errors.Is(err, helper.ErrBadRequest) {
		t.Errorf("expected ErrBadRequest for invalid overdue bool, got %v", err)
	}
	if _, err := service.ParseDebtFilter("open", "", "", "2026-04-01", "2026-04-15"); !errors.Is(err, helper.ErrBadRequest) {
		t.Errorf("expected ErrBadRequest for due_after > due_before, got %v", err)
	}
}

func TestResolveExportDateRangeAndBuildCSVs(t *testing.T) {
	now := time.Date(2026, 4, 20, 9, 0, 0, 0, time.UTC)

	start, end, err := service.ResolveExportDateRange("", "", "", "", now)
	if err != nil || start != "2026-04-01" || end != "2026-04-20" {
		t.Fatalf("unexpected default range: %s to %s (err=%v)", start, end, err)
	}

	start, end, err = service.ResolveExportDateRange("", "", "2026-02", "", now)
	if err != nil || start != "2026-02-01" || end != "2026-02-28" {
		t.Fatalf("unexpected month range: %s to %s (err=%v)", start, end, err)
	}

	if _, _, err := service.ResolveExportDateRange("2026-05-01", "2026-04-01", "", "", now); !errors.Is(err, helper.ErrBadRequest) {
		t.Errorf("expected ErrBadRequest for inverted range, got %v", err)
	}

	data := &model.FinancialExportData{
		Summary: model.FinancialSummary{
			StartDate:         "2026-04-01",
			EndDate:           "2026-04-20",
			TotalTransactions: 1,
			TotalSubtotal:     100000,
			TotalDiscount:     5000,
			TotalGrossSales:   95000,
			TotalCOGS:         60000,
			GrossProfit:       35000,
			TotalExpenses:     10000,
			NetProfit:         25000,
			TotalUnpaidDebt:   20000,
			TotalOverdueDebt:  15000,
		},
		Transactions: []model.TransactionExportRow{
			{
				InvoiceNo:      "INV-20260415-001",
				CreatedAt:      time.Date(2026, 4, 15, 11, 30, 0, 0, time.UTC),
				CashierName:    "Budi",
				CustomerName:   "=SUM(A1:A2)",
				PaymentMethod:  "split",
				PaymentDetails: "cash:50000.00; qris:45000.00",
				Status:         "paid",
				Subtotal:       100000,
				Discount:       5000,
				Total:          95000,
				PaidAmount:     95000,
				COGS:           60000,
				GrossProfit:    35000,
				Note:           "+catatan uji",
			},
		},
	}

	csvBytes, err := service.BuildFinancialReportCSV(data, "full")
	if err != nil {
		t.Fatalf("failed building financial csv: %v", err)
	}

	reader := csv.NewReader(bytes.NewReader(csvBytes))
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil {
		t.Fatalf("generated CSV is invalid: %v", err)
	}
	if len(records) < 15 {
		t.Fatalf("expected at least 15 CSV rows, got %d", len(records))
	}

	content := string(csvBytes)
	if !strings.Contains(content, "RINGKASAN LABA RUGI") || !strings.Contains(content, "RINGKASAN TRANSAKSI") {
		t.Errorf("missing expected CSV section headers")
	}
	if !strings.Contains(content, "'=SUM(A1:A2)") || !strings.Contains(content, "'+catatan uji") {
		t.Errorf("expected CSV formula cells to be sanitized, got:\n%s", content)
	}
	if !strings.Contains(content, "cash:50000.00; qris:45000.00") {
		t.Errorf("expected split payment breakdown in CSV")
	}

	dueDate := "2026-04-10"
	debtCSV, err := service.BuildDebtsReportCSV([]model.Debt{
		{
			ID:           "debt-1",
			InvoiceNo:    "INV-001",
			CustomerName: "=CMD()",
			DueDate:      &dueDate,
			Status:       "open",
			IsOverdue:    true,
			DaysOverdue:  10,
			Amount:       100000,
			Remaining:    60000,
			CreatedAt:    now,
		},
	})
	if err != nil {
		t.Fatalf("failed building debts csv: %v", err)
	}
	if !strings.Contains(string(debtCSV), "'=CMD()") || !strings.Contains(string(debtCSV), "60000.00") {
		t.Errorf("unexpected debts csv:\n%s", string(debtCSV))
	}

	expCSV, err := service.BuildExpensesReportCSV([]model.Expense{
		{
			ID:       "exp-1",
			Category: "listrik",
			Amount:   75000,
			Note:     "@tagihan",
			SpentAt:  now,
		},
	}, "2026-04-01", "2026-04-20")
	if err != nil {
		t.Fatalf("failed building expenses csv: %v", err)
	}
	if !strings.Contains(string(expCSV), "'@tagihan") || !strings.Contains(string(expCSV), "75000.00") {
		t.Errorf("unexpected expenses csv:\n%s", string(expCSV))
	}
}

func TestPOSFinanceProEndpoints(t *testing.T) {
	const jwtSecret = "pos_finance_test_secret"
	bizID := "biz-pos-001"
	ownerID := "owner-pos-001"
	cashierID := "cashier-pos-001"
	now := time.Date(2026, 4, 20, 10, 0, 0, 0, time.UTC)

	txRepo := newFakeTransactionRepo()
	txRepo.transactions["tx-debt-1"] = &model.Transaction{
		ID:            "tx-debt-1",
		BusinessID:    bizID,
		InvoiceNo:     "INV-OLD-001",
		Subtotal:      100000,
		Total:         100000,
		PaidAmount:    40000,
		PaymentMethod: "cash",
		Status:        "partial",
		CreatedAt:     now.AddDate(0, 0, -15),
	}

	debtRepo := newFakeDebtRepo(now, txRepo)
	overdueDate := "2026-04-10"
	upcomingDate := "2026-04-22"
	debtRepo.debts["debt-overdue"] = &model.Debt{
		ID:            "debt-overdue",
		BusinessID:    bizID,
		CustomerID:    "cust-1",
		CustomerName:  "Pak Slamet",
		TransactionID: "tx-debt-1",
		InvoiceNo:     "INV-OLD-001",
		Amount:        100000,
		Remaining:     60000,
		DueDate:       &overdueDate,
		Status:        "open",
		CreatedAt:     now.AddDate(0, 0, -15),
	}
	debtRepo.debts["debt-upcoming"] = &model.Debt{
		ID:            "debt-upcoming",
		BusinessID:    bizID,
		CustomerID:    "cust-2",
		CustomerName:  "Bu Ani",
		TransactionID: "tx-old-2",
		InvoiceNo:     "INV-OLD-002",
		Amount:        50000,
		Remaining:     50000,
		DueDate:       &upcomingDate,
		Status:        "open",
		CreatedAt:     now.AddDate(0, 0, -2),
	}

	expenseRepo := newFakeExpenseRepo()
	customerRepo := newFakeCustomerRepo()
	phone := "081234567890"
	customerRepo.customers["cust-1"] = &model.Customer{
		ID:         "cust-1",
		BusinessID: bizID,
		Name:       "Pak Slamet",
		Phone:      &phone,
		CreatedAt:  now,
	}

	reportRepo := &fakeReportRepo{
		exportData: &model.FinancialExportData{
			Summary: model.FinancialSummary{
				TotalTransactions: 2,
				TotalSubtotal:     200000,
				TotalDiscount:     10000,
				TotalGrossSales:   190000,
				TotalCOGS:         120000,
				GrossProfit:       70000,
				TotalExpenses:     20000,
				NetProfit:         50000,
				TotalUnpaidDebt:   110000,
				TotalOverdueDebt:  60000,
			},
			Transactions: []model.TransactionExportRow{
				{
					InvoiceNo:      "INV-20260415-001",
					CreatedAt:      now,
					CashierName:    "Kasir 1",
					CustomerName:   "Pak Slamet",
					PaymentMethod:  "split",
					PaymentDetails: "cash:50000.00; qris:50000.00",
					Status:         "paid",
					Subtotal:       100000,
					Discount:       0,
					Total:          100000,
					PaidAmount:     100000,
					COGS:           60000,
					GrossProfit:    40000,
				},
			},
		},
		cashierSummary: &model.CashierSummaryResponse{
			Date:               "2026-04-20",
			TotalTransactions:  2,
			TotalSales:         200000,
			TotalSalesPaid:     150000,
			TotalChangeGiven:   10000,
			TotalDebtCreated:   50000,
			TotalDebtCollected: 60000,
			TotalExpenses:      20000,
			TotalCashIn:        210000,
			EstimatedCashNet:   120000,
			ByMethod: []model.PaymentMethodBreakdown{
				{Method: "cash", SalesAmount: 90000, DebtPaymentAmount: 60000, TotalIn: 150000, PaymentCount: 3},
				{Method: "qris", SalesAmount: 60000, DebtPaymentAmount: 0, TotalIn: 60000, PaymentCount: 1},
				{Method: "transfer", SalesAmount: 0, DebtPaymentAmount: 0, TotalIn: 0, PaymentCount: 0},
			},
		},
		dynamicReport: &model.DynamicFinancialReportResponse{
			Summary: model.FinancialSummary{
				TotalTransactions: 2,
				TotalGrossSales:   190000,
				TotalCOGS:         120000,
				GrossProfit:       70000,
				TotalExpenses:     20000,
				NetProfit:         50000,
			},
			ExpensesByCategory: []model.ExpenseCategoryBreakdown{
				{Category: "listrik", TotalAmount: 20000, Count: 1},
			},
			DailyTrend: []model.DailyTrendItem{
				{Date: "2026-04-20", TotalTransactions: 2, TotalSales: 190000, GrossProfit: 70000, TotalExpenses: 20000, NetProfit: 50000},
			},
		},
		debts: []model.Debt{*debtRepo.debts["debt-overdue"]},
		expenses: []model.Expense{
			{ID: "exp-1", BusinessID: bizID, Category: "listrik", Amount: 20000, Note: "Token", SpentAt: now},
		},
	}

	app := fiber.New()
	cfg := &config.Config{AppName: "WarungKu", JWTSecret: jwtSecret}
	route.SetupRoutes(
		app,
		cfg,
		service.NewAuthService(newFakeUserRepo(), jwtSecret, 60),
		nil,
		nil,
		nil,
		nil,
		nil,
		service.NewCustomerService(customerRepo),
		service.NewTransactionService(txRepo),
		service.NewDebtService(debtRepo),
		service.NewExpenseService(expenseRepo),
		service.NewReportService(reportRepo),
	)

	ownerToken, err := helper.GenerateAccessToken(helper.JWTPayload{
		UserID:     ownerID,
		BusinessID: &bizID,
		Role:       "owner",
	}, jwtSecret, 60)
	if err != nil {
		t.Fatalf("failed generating owner token: %v", err)
	}

	cashierToken, err := helper.GenerateAccessToken(helper.JWTPayload{
		UserID:     cashierID,
		BusinessID: &bizID,
		Role:       "cashier",
	}, jwtSecret, 60)
	if err != nil {
		t.Fatalf("failed generating cashier token: %v", err)
	}

	prodID := "prod-001"
	splitPayload, _ := json.Marshal(model.CreateTransactionRequest{
		Items: []model.CheckoutItemRequest{
			{ProductID: &prodID, Qty: 2},
		},
		Payments: []model.PaymentItemRequest{
			{Method: "cash", Amount: 50000},
			{Method: "qris", Amount: 60000, ReferenceNo: "QRIS-9988"},
		},
		Note: "Bayar split cash dan qris",
	})
	reqSplit := httptest.NewRequest(http.MethodPost, "/api/v1/pos/transactions", bytes.NewReader(splitPayload))
	reqSplit.Header.Set("Authorization", "Bearer "+cashierToken)
	reqSplit.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(reqSplit)
	if err != nil {
		t.Fatalf("split checkout request failed: %v", err)
	}
	if resp.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 201 on split checkout, got %d: %s", resp.StatusCode, string(body))
	}

	var txResp struct {
		Data model.Transaction `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&txResp); err != nil {
		t.Fatalf("failed decoding tx response: %v", err)
	}
	if txResp.Data.PaymentMethod != "split" || txResp.Data.PaidAmount != 110000 || txResp.Data.ChangeAmount != 10000 || len(txResp.Data.Payments) != 2 {
		t.Errorf("unexpected split tx response: %+v", txResp.Data)
	}

	reqTxList := httptest.NewRequest(http.MethodGet, "/api/v1/pos/transactions?search=INV-TEST&page=1&limit=10", nil)
	reqTxList.Header.Set("Authorization", "Bearer "+cashierToken)
	resp, err = app.Test(reqTxList)
	if err != nil {
		t.Fatalf("list transactions failed: %v", err)
	}
	if resp.StatusCode != http.StatusOK || resp.Header.Get("X-Total-Count") != "1" || resp.Header.Get("X-Page") != "1" {
		t.Errorf("unexpected tx list response: status=%d total=%s page=%s", resp.StatusCode, resp.Header.Get("X-Total-Count"), resp.Header.Get("X-Page"))
	}

	reqReceipt := httptest.NewRequest(http.MethodGet, "/api/v1/pos/transactions/"+txResp.Data.ID+"/receipt", nil)
	reqReceipt.Header.Set("Authorization", "Bearer "+cashierToken)
	resp, err = app.Test(reqReceipt)
	if err != nil {
		t.Fatalf("receipt request failed: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on receipt, got %d", resp.StatusCode)
	}
	var receiptResp struct {
		Data model.TransactionReceipt `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&receiptResp); err != nil {
		t.Fatalf("failed decoding receipt: %v", err)
	}
	if receiptResp.Data.BusinessName != "Warung Maju" || len(receiptResp.Data.Payments) != 2 {
		t.Errorf("unexpected receipt data: %+v", receiptResp.Data)
	}

	reqPayments := httptest.NewRequest(http.MethodGet, "/api/v1/pos/transactions/"+txResp.Data.ID+"/payments", nil)
	reqPayments.Header.Set("Authorization", "Bearer "+cashierToken)
	resp, err = app.Test(reqPayments)
	if err != nil {
		t.Fatalf("get payments request failed: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on get transaction payments, got %d", resp.StatusCode)
	}

	reqDebtSummary := httptest.NewRequest(http.MethodGet, "/api/v1/pos/debts/summary?due_within_days=3", nil)
	reqDebtSummary.Header.Set("Authorization", "Bearer "+cashierToken)
	resp, err = app.Test(reqDebtSummary)
	if err != nil {
		t.Fatalf("debt summary request failed: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on debt summary, got %d", resp.StatusCode)
	}
	var debtSummaryResp struct {
		Data model.DebtSummary `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&debtSummaryResp); err != nil {
		t.Fatalf("failed decoding debt summary: %v", err)
	}
	if debtSummaryResp.Data.OverdueCount != 1 || debtSummaryResp.Data.UpcomingDueCount != 1 {
		t.Errorf("unexpected debt summary: %+v", debtSummaryResp.Data)
	}

	reqOverdue := httptest.NewRequest(http.MethodGet, "/api/v1/pos/debts/overdue", nil)
	reqOverdue.Header.Set("Authorization", "Bearer "+cashierToken)
	resp, err = app.Test(reqOverdue)
	if err != nil {
		t.Fatalf("get overdue debts request failed: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on overdue debts, got %d", resp.StatusCode)
	}
	var overdueResp struct {
		Data []model.Debt `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&overdueResp); err != nil {
		t.Fatalf("failed decoding overdue response: %v", err)
	}
	if len(overdueResp.Data) != 1 || overdueResp.Data[0].ID != "debt-overdue" || !overdueResp.Data[0].IsOverdue || overdueResp.Data[0].DaysOverdue != 10 {
		t.Errorf("unexpected overdue debts data: %+v", overdueResp.Data)
	}

	payDebtBody, _ := json.Marshal(model.PayDebtRequest{Amount: 60000, Method: "cash", Note: "Lunas"})
	reqPayDebt := httptest.NewRequest(http.MethodPost, "/api/v1/pos/debts/debt-overdue/payments", bytes.NewReader(payDebtBody))
	reqPayDebt.Header.Set("Authorization", "Bearer "+cashierToken)
	reqPayDebt.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(reqPayDebt)
	if err != nil {
		t.Fatalf("pay debt request failed: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on pay debt, got %d", resp.StatusCode)
	}
	if txRepo.transactions["tx-debt-1"].Status != "paid" || txRepo.transactions["tx-debt-1"].PaidAmount != 100000 {
		t.Errorf("expected transaction status synced to paid, got %+v", txRepo.transactions["tx-debt-1"])
	}

	newDue := "2026-05-05"
	updateDueBody, _ := json.Marshal(model.UpdateDebtDueDateRequest{DueDate: &newDue})
	reqUpdateDue := httptest.NewRequest(http.MethodPatch, "/api/v1/pos/debts/debt-upcoming/due-date", bytes.NewReader(updateDueBody))
	reqUpdateDue.Header.Set("Authorization", "Bearer "+cashierToken)
	reqUpdateDue.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(reqUpdateDue)
	if err != nil {
		t.Fatalf("update due date request failed: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on update due date, got %d", resp.StatusCode)
	}

	badExpBody, _ := json.Marshal(model.CreateExpenseRequest{Category: "invalid_cat", Amount: 10000})
	reqBadExp := httptest.NewRequest(http.MethodPost, "/api/v1/owner/expenses", bytes.NewReader(badExpBody))
	reqBadExp.Header.Set("Authorization", "Bearer "+ownerToken)
	reqBadExp.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(reqBadExp)
	if err != nil {
		t.Fatalf("bad expense request failed: %v", err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400 for invalid expense category, got %d", resp.StatusCode)
	}

	badCustBody, _ := json.Marshal(model.CreateCustomerRequest{Name: "   "})
	reqBadCust := httptest.NewRequest(http.MethodPost, "/api/v1/pos/customers", bytes.NewReader(badCustBody))
	reqBadCust.Header.Set("Authorization", "Bearer "+cashierToken)
	reqBadCust.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(reqBadCust)
	if err != nil {
		t.Fatalf("bad customer request failed: %v", err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400 for blank customer name, got %d", resp.StatusCode)
	}

	reqCustSearch := httptest.NewRequest(http.MethodGet, "/api/v1/pos/customers?search=slamet", nil)
	reqCustSearch.Header.Set("Authorization", "Bearer "+cashierToken)
	resp, err = app.Test(reqCustSearch)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on customer search, got %d err=%v", resp.StatusCode, err)
	}

	reqCustSummary := httptest.NewRequest(http.MethodGet, "/api/v1/pos/customers/cust-1/summary", nil)
	reqCustSummary.Header.Set("Authorization", "Bearer "+cashierToken)
	resp, err = app.Test(reqCustSummary)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on customer summary, got %d err=%v", resp.StatusCode, err)
	}

	reqCashierSummary := httptest.NewRequest(http.MethodGet, "/api/v1/pos/reports/cashier-summary?date=2026-04-20", nil)
	reqCashierSummary.Header.Set("Authorization", "Bearer "+cashierToken)
	resp, err = app.Test(reqCashierSummary)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on cashier summary, got %d err=%v", resp.StatusCode, err)
	}

	reqDynReport := httptest.NewRequest(http.MethodGet, "/api/v1/owner/reports/financial?start_date=2026-04-01&end_date=2026-04-30", nil)
	reqDynReport.Header.Set("Authorization", "Bearer "+ownerToken)
	resp, err = app.Test(reqDynReport)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on dynamic financial report, got %d err=%v", resp.StatusCode, err)
	}

	reqCSVForbidden := httptest.NewRequest(http.MethodGet, "/api/v1/owner/reports/export/csv", nil)
	reqCSVForbidden.Header.Set("Authorization", "Bearer "+cashierToken)
	resp, err = app.Test(reqCSVForbidden)
	if err != nil {
		t.Fatalf("cashier csv request failed: %v", err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("expected 403 for cashier on owner csv export, got %d", resp.StatusCode)
	}

	reqCSV := httptest.NewRequest(http.MethodGet, "/api/v1/owner/reports/export/csv?start_date=2026-04-01&end_date=2026-04-30", nil)
	reqCSV.Header.Set("Authorization", "Bearer "+ownerToken)
	resp, err = app.Test(reqCSV)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on owner csv export, got %d err=%v", resp.StatusCode, err)
	}
	if !strings.Contains(resp.Header.Get("Content-Type"), "text/csv") {
		t.Errorf("expected text/csv Content-Type, got %q", resp.Header.Get("Content-Type"))
	}

	reqDebtsCSV := httptest.NewRequest(http.MethodGet, "/api/v1/owner/reports/export/debts-csv?overdue=true", nil)
	reqDebtsCSV.Header.Set("Authorization", "Bearer "+ownerToken)
	resp, err = app.Test(reqDebtsCSV)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on debts csv export, got %d err=%v", resp.StatusCode, err)
	}
	if !strings.Contains(resp.Header.Get("Content-Disposition"), "laporan-piutang-overdue-") {
		t.Errorf("unexpected debts csv filename header: %q", resp.Header.Get("Content-Disposition"))
	}

	reqExpensesCSV := httptest.NewRequest(http.MethodGet, "/api/v1/owner/reports/export/expenses-csv?start_date=2026-04-01&end_date=2026-04-30", nil)
	reqExpensesCSV.Header.Set("Authorization", "Bearer "+ownerToken)
	resp, err = app.Test(reqExpensesCSV)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on expenses csv export, got %d err=%v", resp.StatusCode, err)
	}
	if !strings.Contains(resp.Header.Get("Content-Disposition"), "laporan-pengeluaran-2026-04-01-to-2026-04-30.csv") {
		t.Errorf("unexpected expenses csv filename header: %q", resp.Header.Get("Content-Disposition"))
	}
}
