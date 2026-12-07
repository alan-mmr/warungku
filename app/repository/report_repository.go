package repository

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"

	"warungku/app/model"
	"warungku/helper"

	"github.com/jackc/pgx/v5/pgxpool"
)

type ReportRepository interface {
	GetDailyReport(ctx context.Context, businessID, date string) (*model.DailyReportResponse, error)
	GetMonthlyReport(ctx context.Context, businessID, month string) (*model.MonthlyReportResponse, error)
	GetTopProducts(ctx context.Context, businessID string, limit int) ([]model.TopProductItem, error)
	GetCashierSummary(ctx context.Context, businessID, date string) (*model.CashierSummaryResponse, error)
	GetDynamicFinancialReport(ctx context.Context, businessID, startDate, endDate string) (*model.DynamicFinancialReportResponse, error)
	GetDebtAgingReport(ctx context.Context, businessID string) (*model.DebtAgingReportResponse, error)
	GetCashierPerformance(ctx context.Context, businessID, startDate, endDate string) (*model.CashierPerformanceResponse, error)
	GetPaymentMethodAnalytics(ctx context.Context, businessID, startDate, endDate string) (*model.PaymentMethodAnalyticsResponse, error)
	GetInventoryValuation(ctx context.Context, businessID string) (*model.InventoryValuationResponse, error)
	GetOwnerDashboard(ctx context.Context, businessID string) (*model.OwnerDashboardResponse, error)
	GetFinancialExportData(ctx context.Context, businessID, startDate, endDate string) (*model.FinancialExportData, error)
	GetDebtsForExport(ctx context.Context, businessID string, filter model.DebtFilter) ([]model.Debt, error)
	GetExpensesForExport(ctx context.Context, businessID, startDate, endDate, category string) ([]model.Expense, error)
	GetPurchasesForExport(ctx context.Context, businessID, startDate, endDate, supplierID string) ([]model.StockPurchase, error)
}

type reportRepository struct {
	pool *pgxpool.Pool
}

func NewReportRepository(pool *pgxpool.Pool) ReportRepository {
	return &reportRepository{pool: pool}
}

func (r *reportRepository) GetDailyReport(ctx context.Context, businessID, date string) (*model.DailyReportResponse, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	if date == "" {
		date = time.Now().Format("2006-01-02")
	}

	report := model.DailyReportResponse{Date: date}

	salesQuery := `
		SELECT COALESCE(SUM(total), 0), COUNT(id)
		FROM transactions
		WHERE business_id = $1 AND status != 'void' AND DATE(created_at) = $2::date
	`
	if err := r.pool.QueryRow(ctx, salesQuery, businessID, date).Scan(&report.TotalGrossSales, &report.TotalTransactions); err != nil {
		return nil, err
	}

	var totalCOGS float64
	cogsQuery := `
		SELECT COALESCE(SUM(ti.cost_price * ti.qty), 0)
		FROM transaction_items ti
		JOIN transactions t ON ti.transaction_id = t.id
		WHERE t.business_id = $1 AND t.status != 'void' AND DATE(t.created_at) = $2::date
	`
	if err := r.pool.QueryRow(ctx, cogsQuery, businessID, date).Scan(&totalCOGS); err != nil {
		return nil, err
	}

	expenseQuery := `
		SELECT COALESCE(SUM(amount), 0)
		FROM expenses
		WHERE business_id = $1 AND DATE(spent_at) = $2::date
	`
	if err := r.pool.QueryRow(ctx, expenseQuery, businessID, date).Scan(&report.TotalExpenses); err != nil {
		return nil, err
	}

	report.GrossProfit = report.TotalGrossSales - totalCOGS
	report.NetProfit = report.GrossProfit - report.TotalExpenses
	return &report, nil
}

func (r *reportRepository) GetMonthlyReport(ctx context.Context, businessID, month string) (*model.MonthlyReportResponse, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	if month == "" {
		month = time.Now().Format("2006-01")
	}

	report := model.MonthlyReportResponse{Month: month}

	salesQuery := `
		SELECT COALESCE(SUM(total), 0), COUNT(id)
		FROM transactions
		WHERE business_id = $1 AND status != 'void' AND TO_CHAR(created_at, 'YYYY-MM') = $2
	`
	if err := r.pool.QueryRow(ctx, salesQuery, businessID, month).Scan(&report.TotalGrossSales, &report.TotalTransactions); err != nil {
		return nil, err
	}

	var totalCOGS float64
	cogsQuery := `
		SELECT COALESCE(SUM(ti.cost_price * ti.qty), 0)
		FROM transaction_items ti
		JOIN transactions t ON ti.transaction_id = t.id
		WHERE t.business_id = $1 AND t.status != 'void' AND TO_CHAR(t.created_at, 'YYYY-MM') = $2
	`
	if err := r.pool.QueryRow(ctx, cogsQuery, businessID, month).Scan(&totalCOGS); err != nil {
		return nil, err
	}

	expenseQuery := `
		SELECT COALESCE(SUM(amount), 0)
		FROM expenses
		WHERE business_id = $1 AND TO_CHAR(spent_at, 'YYYY-MM') = $2
	`
	if err := r.pool.QueryRow(ctx, expenseQuery, businessID, month).Scan(&report.TotalExpenses); err != nil {
		return nil, err
	}

	debtQuery := `
		SELECT COALESCE(SUM(remaining), 0)
		FROM debts
		WHERE business_id = $1 AND status = 'open'
	`
	if err := r.pool.QueryRow(ctx, debtQuery, businessID).Scan(&report.TotalUnpaidDebt); err != nil {
		return nil, err
	}

	report.GrossProfit = report.TotalGrossSales - totalCOGS
	report.NetProfit = report.GrossProfit - report.TotalExpenses
	return &report, nil
}

func (r *reportRepository) GetTopProducts(ctx context.Context, businessID string, limit int) ([]model.TopProductItem, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	if limit <= 0 {
		limit = 5
	}

	query := `
		SELECT COALESCE(ti.product_id::text, ''), ti.product_name, SUM(ti.qty), SUM(ti.subtotal)
		FROM transaction_items ti
		JOIN transactions t ON ti.transaction_id = t.id
		WHERE t.business_id = $1 AND t.status != 'void'
		GROUP BY ti.product_id, ti.product_name
		ORDER BY SUM(ti.qty) DESC
		LIMIT $2
	`
	rows, err := r.pool.Query(ctx, query, businessID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []model.TopProductItem
	for rows.Next() {
		var item model.TopProductItem
		if err := rows.Scan(&item.ProductID, &item.ProductName, &item.TotalQty, &item.TotalSales); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if list == nil {
		list = []model.TopProductItem{}
	}

	return list, nil
}

func (r *reportRepository) GetCashierSummary(ctx context.Context, businessID, date string) (*model.CashierSummaryResponse, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	if date == "" {
		date = time.Now().Format("2006-01-02")
	}

	summary := &model.CashierSummaryResponse{
		Date: date,
	}

	txAggQuery := `
		SELECT
			COUNT(id) FILTER (WHERE status != 'void'),
			COUNT(id) FILTER (WHERE status = 'void'),
			COALESCE(SUM(total) FILTER (WHERE status != 'void'), 0),
			COALESCE(SUM(GREATEST(paid_amount - total, 0)) FILTER (WHERE status != 'void'), 0)
		FROM transactions
		WHERE business_id = $1 AND DATE(created_at) = $2::date
	`
	if err := r.pool.QueryRow(ctx, txAggQuery, businessID, date).Scan(
		&summary.TotalTransactions,
		&summary.VoidTransactions,
		&summary.TotalSales,
		&summary.TotalChangeGiven,
	); err != nil {
		return nil, err
	}

	debtCreatedQuery := `
		SELECT COALESCE(SUM(d.remaining + COALESCE(dp.paid_sum, 0)), 0)
		FROM debts d
		LEFT JOIN (
			SELECT debt_id, SUM(amount) AS paid_sum
			FROM debt_payments
			GROUP BY debt_id
		) dp ON dp.debt_id = d.id
		WHERE d.business_id = $1
		  AND d.status != 'cancelled'
		  AND DATE(d.created_at) = $2::date
	`
	if err := r.pool.QueryRow(ctx, debtCreatedQuery, businessID, date).Scan(&summary.TotalDebtCreated); err != nil {
		return nil, err
	}

	expenseQuery := `
		SELECT COALESCE(SUM(amount), 0)
		FROM expenses
		WHERE business_id = $1 AND DATE(spent_at) = $2::date
	`
	if err := r.pool.QueryRow(ctx, expenseQuery, businessID, date).Scan(&summary.TotalExpenses); err != nil {
		return nil, err
	}

	methodMap := map[string]*model.PaymentMethodBreakdown{
		"cash":     {Method: "cash"},
		"qris":     {Method: "qris"},
		"transfer": {Method: "transfer"},
	}

	salesPayQuery := `
		SELECT method, COALESCE(SUM(amount), 0), COUNT(*)
		FROM (
			SELECT tp.method AS method, tp.amount AS amount
			FROM transaction_payments tp
			JOIN transactions t ON tp.transaction_id = t.id
			WHERE t.business_id = $1
			  AND t.status != 'void'
			  AND DATE(tp.paid_at) = $2::date
			UNION ALL
			SELECT
				CASE
					WHEN t.payment_method IN ('cash', 'qris', 'transfer') THEN t.payment_method
					ELSE 'cash'
				END AS method,
				GREATEST(
					t.paid_amount - COALESCE((
						SELECT SUM(dp.amount)
						FROM debt_payments dp
						JOIN debts d ON dp.debt_id = d.id
						WHERE d.transaction_id = t.id
					), 0),
					0
				) AS amount
			FROM transactions t
			WHERE t.business_id = $1
			  AND t.status != 'void'
			  AND t.paid_amount > 0
			  AND DATE(t.created_at) = $2::date
			  AND NOT EXISTS (
				SELECT 1 FROM transaction_payments tp WHERE tp.transaction_id = t.id
			  )
		) combined_sales_payments
		WHERE amount > 0
		GROUP BY method
	`
	salesRows, err := r.pool.Query(ctx, salesPayQuery, businessID, date)
	if err != nil {
		return nil, err
	}
	defer salesRows.Close()

	for salesRows.Next() {
		var method string
		var amount float64
		var count int
		if err := salesRows.Scan(&method, &amount, &count); err != nil {
			return nil, err
		}
		entry, ok := methodMap[method]
		if !ok {
			entry = &model.PaymentMethodBreakdown{Method: method}
			methodMap[method] = entry
		}
		entry.SalesAmount += amount
		entry.PaymentCount += count
	}
	if err := salesRows.Err(); err != nil {
		return nil, err
	}

	debtPayQuery := `
		SELECT dp.method, COALESCE(SUM(dp.amount), 0), COUNT(dp.id)
		FROM debt_payments dp
		JOIN debts d ON dp.debt_id = d.id
		WHERE d.business_id = $1
		  AND d.status != 'cancelled'
		  AND DATE(dp.paid_at) = $2::date
		GROUP BY dp.method
	`
	debtRows, err := r.pool.Query(ctx, debtPayQuery, businessID, date)
	if err != nil {
		return nil, err
	}
	defer debtRows.Close()

	for debtRows.Next() {
		var method string
		var amount float64
		var count int
		if err := debtRows.Scan(&method, &amount, &count); err != nil {
			return nil, err
		}
		entry, ok := methodMap[method]
		if !ok {
			entry = &model.PaymentMethodBreakdown{Method: method}
			methodMap[method] = entry
		}
		entry.DebtPaymentAmount += amount
		entry.PaymentCount += count
	}
	if err := debtRows.Err(); err != nil {
		return nil, err
	}

	orderedMethods := []string{"cash", "qris", "transfer"}
	for k := range methodMap {
		if k != "cash" && k != "qris" && k != "transfer" {
			orderedMethods = append(orderedMethods, k)
		}
	}

	var cashInTotal float64
	for _, m := range orderedMethods {
		entry := methodMap[m]
		entry.TotalIn = entry.SalesAmount + entry.DebtPaymentAmount
		summary.TotalSalesPaid += entry.SalesAmount
		summary.TotalDebtCollected += entry.DebtPaymentAmount
		if m == "cash" {
			cashInTotal = entry.TotalIn
		}
		summary.ByMethod = append(summary.ByMethod, *entry)
	}

	summary.TotalCashIn = summary.TotalSalesPaid + summary.TotalDebtCollected
	summary.EstimatedCashNet = cashInTotal - summary.TotalChangeGiven - summary.TotalExpenses

	return summary, nil
}

func (r *reportRepository) queryFinancialSummary(ctx context.Context, businessID, startDate, endDate string) (model.FinancialSummary, error) {
	summary := model.FinancialSummary{
		StartDate: startDate,
		EndDate:   endDate,
	}

	salesQuery := `
		SELECT
			COUNT(id),
			COALESCE(SUM(subtotal), 0),
			COALESCE(SUM(discount), 0),
			COALESCE(SUM(total), 0)
		FROM transactions
		WHERE business_id = $1
		  AND status != 'void'
		  AND DATE(created_at) >= $2::date
		  AND DATE(created_at) <= $3::date
	`
	if err := r.pool.QueryRow(ctx, salesQuery, businessID, startDate, endDate).Scan(
		&summary.TotalTransactions,
		&summary.TotalSubtotal,
		&summary.TotalDiscount,
		&summary.TotalGrossSales,
	); err != nil {
		return summary, err
	}

	cogsQuery := `
		SELECT COALESCE(SUM(ti.cost_price * ti.qty), 0)
		FROM transaction_items ti
		JOIN transactions t ON ti.transaction_id = t.id
		WHERE t.business_id = $1
		  AND t.status != 'void'
		  AND DATE(t.created_at) >= $2::date
		  AND DATE(t.created_at) <= $3::date
	`
	if err := r.pool.QueryRow(ctx, cogsQuery, businessID, startDate, endDate).Scan(&summary.TotalCOGS); err != nil {
		return summary, err
	}

	expenseQuery := `
		SELECT COALESCE(SUM(amount), 0)
		FROM expenses
		WHERE business_id = $1
		  AND DATE(spent_at) >= $2::date
		  AND DATE(spent_at) <= $3::date
	`
	if err := r.pool.QueryRow(ctx, expenseQuery, businessID, startDate, endDate).Scan(&summary.TotalExpenses); err != nil {
		return summary, err
	}

	debtQuery := `
		SELECT
			COALESCE(SUM(remaining), 0),
			COALESCE(SUM(CASE WHEN due_date IS NOT NULL AND due_date < CURRENT_DATE THEN remaining ELSE 0 END), 0)
		FROM debts
		WHERE business_id = $1 AND status = 'open'
	`
	if err := r.pool.QueryRow(ctx, debtQuery, businessID).Scan(&summary.TotalUnpaidDebt, &summary.TotalOverdueDebt); err != nil {
		return summary, err
	}

	summary.GrossProfit = summary.TotalGrossSales - summary.TotalCOGS
	summary.NetProfit = summary.GrossProfit - summary.TotalExpenses
	return summary, nil
}

func (r *reportRepository) GetDynamicFinancialReport(ctx context.Context, businessID, startDate, endDate string) (*model.DynamicFinancialReportResponse, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	summary, err := r.queryFinancialSummary(ctx, businessID, startDate, endDate)
	if err != nil {
		return nil, err
	}

	catQuery := `
		SELECT category, COALESCE(SUM(amount), 0), COUNT(id)
		FROM expenses
		WHERE business_id = $1
		  AND DATE(spent_at) >= $2::date
		  AND DATE(spent_at) <= $3::date
		GROUP BY category
		ORDER BY SUM(amount) DESC, category ASC
	`
	catRows, err := r.pool.Query(ctx, catQuery, businessID, startDate, endDate)
	if err != nil {
		return nil, err
	}
	defer catRows.Close()

	var categories []model.ExpenseCategoryBreakdown
	for catRows.Next() {
		var item model.ExpenseCategoryBreakdown
		if err := catRows.Scan(&item.Category, &item.TotalAmount, &item.Count); err != nil {
			return nil, err
		}
		categories = append(categories, item)
	}
	if err := catRows.Err(); err != nil {
		return nil, err
	}
	if categories == nil {
		categories = []model.ExpenseCategoryBreakdown{}
	}

	trendMap := make(map[string]*model.DailyTrendItem)
	getOrCreateTrend := func(day string) *model.DailyTrendItem {
		if existing, ok := trendMap[day]; ok {
			return existing
		}
		item := &model.DailyTrendItem{Date: day}
		trendMap[day] = item
		return item
	}

	dailySalesQuery := `
		SELECT TO_CHAR(DATE(created_at), 'YYYY-MM-DD'), COUNT(id), COALESCE(SUM(total), 0)
		FROM transactions
		WHERE business_id = $1
		  AND status != 'void'
		  AND DATE(created_at) >= $2::date
		  AND DATE(created_at) <= $3::date
		GROUP BY DATE(created_at)
	`
	sRows, err := r.pool.Query(ctx, dailySalesQuery, businessID, startDate, endDate)
	if err != nil {
		return nil, err
	}
	defer sRows.Close()

	for sRows.Next() {
		var day string
		var txCount int
		var totalSales float64
		if err := sRows.Scan(&day, &txCount, &totalSales); err != nil {
			return nil, err
		}
		entry := getOrCreateTrend(day)
		entry.TotalTransactions = txCount
		entry.TotalSales = totalSales
		entry.GrossProfit = totalSales
	}
	if err := sRows.Err(); err != nil {
		return nil, err
	}

	dailyCOGSQuery := `
		SELECT TO_CHAR(DATE(t.created_at), 'YYYY-MM-DD'), COALESCE(SUM(ti.cost_price * ti.qty), 0)
		FROM transaction_items ti
		JOIN transactions t ON ti.transaction_id = t.id
		WHERE t.business_id = $1
		  AND t.status != 'void'
		  AND DATE(t.created_at) >= $2::date
		  AND DATE(t.created_at) <= $3::date
		GROUP BY DATE(t.created_at)
	`
	cRows, err := r.pool.Query(ctx, dailyCOGSQuery, businessID, startDate, endDate)
	if err != nil {
		return nil, err
	}
	defer cRows.Close()

	for cRows.Next() {
		var day string
		var cogs float64
		if err := cRows.Scan(&day, &cogs); err != nil {
			return nil, err
		}
		entry := getOrCreateTrend(day)
		entry.GrossProfit = entry.TotalSales - cogs
	}
	if err := cRows.Err(); err != nil {
		return nil, err
	}

	dailyExpQuery := `
		SELECT TO_CHAR(DATE(spent_at), 'YYYY-MM-DD'), COALESCE(SUM(amount), 0)
		FROM expenses
		WHERE business_id = $1
		  AND DATE(spent_at) >= $2::date
		  AND DATE(spent_at) <= $3::date
		GROUP BY DATE(spent_at)
	`
	eRows, err := r.pool.Query(ctx, dailyExpQuery, businessID, startDate, endDate)
	if err != nil {
		return nil, err
	}
	defer eRows.Close()

	for eRows.Next() {
		var day string
		var totalExp float64
		if err := eRows.Scan(&day, &totalExp); err != nil {
			return nil, err
		}
		entry := getOrCreateTrend(day)
		entry.TotalExpenses = totalExp
	}
	if err := eRows.Err(); err != nil {
		return nil, err
	}

	dates := make([]string, 0, len(trendMap))
	for d := range trendMap {
		dates = append(dates, d)
	}
	sort.Strings(dates)

	trend := make([]model.DailyTrendItem, 0, len(dates))
	for _, d := range dates {
		item := trendMap[d]
		item.NetProfit = item.GrossProfit - item.TotalExpenses
		trend = append(trend, *item)
	}

	return &model.DynamicFinancialReportResponse{
		Summary:            summary,
		ExpensesByCategory: categories,
		DailyTrend:         trend,
	}, nil
}

func (r *reportRepository) GetFinancialExportData(ctx context.Context, businessID, startDate, endDate string) (*model.FinancialExportData, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	summary, err := r.queryFinancialSummary(ctx, businessID, startDate, endDate)
	if err != nil {
		return nil, err
	}

	txQuery := `
		SELECT
			t.invoice_no,
			t.created_at,
			COALESCE(u.name, ''),
			COALESCE(c.name, ''),
			t.payment_method,
			COALESCE(p.payment_details, ''),
			t.status,
			t.subtotal,
			t.discount,
			t.total,
			t.paid_amount,
			CASE WHEN t.status = 'void' THEN 0 ELSE COALESCE(i.total_cogs, 0) END,
			CASE WHEN t.status = 'void' THEN 0 ELSE t.total - COALESCE(i.total_cogs, 0) END,
			COALESCE(t.note, '')
		FROM transactions t
		LEFT JOIN users u ON t.cashier_id = u.id
		LEFT JOIN customers c ON t.customer_id = c.id
		LEFT JOIN (
			SELECT transaction_id, COALESCE(SUM(cost_price * qty), 0) AS total_cogs
			FROM transaction_items
			GROUP BY transaction_id
		) i ON i.transaction_id = t.id
		LEFT JOIN (
			SELECT
				transaction_id,
				STRING_AGG(method || ':' || TO_CHAR(amount, 'FM999999999990.00'), '; ' ORDER BY paid_at ASC, id ASC) AS payment_details
			FROM transaction_payments
			GROUP BY transaction_id
		) p ON p.transaction_id = t.id
		WHERE t.business_id = $1
		  AND DATE(t.created_at) >= $2::date
		  AND DATE(t.created_at) <= $3::date
		ORDER BY t.created_at ASC, t.id ASC
	`
	rows, err := r.pool.Query(ctx, txQuery, businessID, startDate, endDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var transactions []model.TransactionExportRow
	for rows.Next() {
		var row model.TransactionExportRow
		if err := rows.Scan(
			&row.InvoiceNo,
			&row.CreatedAt,
			&row.CashierName,
			&row.CustomerName,
			&row.PaymentMethod,
			&row.PaymentDetails,
			&row.Status,
			&row.Subtotal,
			&row.Discount,
			&row.Total,
			&row.PaidAmount,
			&row.COGS,
			&row.GrossProfit,
			&row.Note,
		); err != nil {
			return nil, err
		}
		transactions = append(transactions, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if transactions == nil {
		transactions = []model.TransactionExportRow{}
	}

	return &model.FinancialExportData{
		Summary:      summary,
		Transactions: transactions,
	}, nil
}

func (r *reportRepository) GetDebtsForExport(ctx context.Context, businessID string, filter model.DebtFilter) ([]model.Debt, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	query := `
		SELECT
			d.id,
			d.business_id,
			d.customer_id,
			COALESCE(c.name, ''),
			COALESCE(c.phone, ''),
			d.transaction_id,
			COALESCE(t.invoice_no, ''),
			d.amount,
			d.remaining,
			TO_CHAR(d.due_date, 'YYYY-MM-DD'),
			(d.status = 'open' AND d.due_date IS NOT NULL AND d.due_date < CURRENT_DATE),
			CASE
				WHEN d.status = 'open' AND d.due_date IS NOT NULL AND d.due_date < CURRENT_DATE
				THEN (CURRENT_DATE - d.due_date)::int
				ELSE 0
			END,
			d.status,
			d.created_at
		FROM debts d
		LEFT JOIN customers c ON d.customer_id = c.id
		LEFT JOIN transactions t ON d.transaction_id = t.id
		WHERE d.business_id = $1
	`
	args := []any{businessID}
	argIdx := 2

	if filter.Status != "" {
		query += fmt.Sprintf(" AND d.status = $%d", argIdx)
		args = append(args, filter.Status)
		argIdx++
	}
	if filter.CustomerID != "" {
		query += fmt.Sprintf(" AND d.customer_id = $%d", argIdx)
		args = append(args, filter.CustomerID)
		argIdx++
	}
	if filter.OverdueOnly {
		query += " AND d.status = 'open' AND d.due_date IS NOT NULL AND d.due_date < CURRENT_DATE"
	}
	if filter.DueBefore != "" {
		query += fmt.Sprintf(" AND d.due_date IS NOT NULL AND d.due_date <= $%d::date", argIdx)
		args = append(args, filter.DueBefore)
		argIdx++
	}
	if filter.DueAfter != "" {
		query += fmt.Sprintf(" AND d.due_date IS NOT NULL AND d.due_date >= $%d::date", argIdx)
		args = append(args, filter.DueAfter)
		argIdx++
	}

	query += " ORDER BY d.due_date ASC NULLS LAST, d.created_at DESC"

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var debts []model.Debt
	for rows.Next() {
		var d model.Debt
		if err := rows.Scan(
			&d.ID, &d.BusinessID, &d.CustomerID, &d.CustomerName, &d.CustomerPhone,
			&d.TransactionID, &d.InvoiceNo, &d.Amount, &d.Remaining, &d.DueDate,
			&d.IsOverdue, &d.DaysOverdue, &d.Status, &d.CreatedAt,
		); err != nil {
			return nil, err
		}
		debts = append(debts, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if debts == nil {
		debts = []model.Debt{}
	}

	return debts, nil
}

func (r *reportRepository) GetExpensesForExport(ctx context.Context, businessID, startDate, endDate, category string) ([]model.Expense, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	query := `
		SELECT id, business_id, category, amount, COALESCE(note, ''), spent_at, created_by, created_at
		FROM expenses
		WHERE business_id = $1
		  AND DATE(spent_at) >= $2::date
		  AND DATE(spent_at) <= $3::date
	`
	args := []any{businessID, startDate, endDate}
	if category != "" {
		query += " AND category = $4"
		args = append(args, category)
	}
	query += " ORDER BY spent_at ASC, created_at ASC"

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var expenses []model.Expense
	for rows.Next() {
		var e model.Expense
		if err := rows.Scan(&e.ID, &e.BusinessID, &e.Category, &e.Amount, &e.Note, &e.SpentAt, &e.CreatedBy, &e.CreatedAt); err != nil {
			return nil, err
		}
		expenses = append(expenses, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if expenses == nil {
		expenses = []model.Expense{}
	}

	return expenses, nil
}

func (r *reportRepository) GetDebtAgingReport(ctx context.Context, businessID string) (*model.DebtAgingReportResponse, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	report := &model.DebtAgingReportResponse{
		TopDebtors: []model.TopDebtorItem{},
	}

	bucketQuery := `
		SELECT
			COUNT(id),
			COALESCE(SUM(remaining), 0),
			COUNT(id) FILTER (WHERE due_date IS NULL OR due_date >= CURRENT_DATE),
			COALESCE(SUM(remaining) FILTER (WHERE due_date IS NULL OR due_date >= CURRENT_DATE), 0),
			COUNT(id) FILTER (WHERE due_date IS NOT NULL AND (CURRENT_DATE - due_date) BETWEEN 1 AND 7),
			COALESCE(SUM(remaining) FILTER (WHERE due_date IS NOT NULL AND (CURRENT_DATE - due_date) BETWEEN 1 AND 7), 0),
			COUNT(id) FILTER (WHERE due_date IS NOT NULL AND (CURRENT_DATE - due_date) BETWEEN 8 AND 30),
			COALESCE(SUM(remaining) FILTER (WHERE due_date IS NOT NULL AND (CURRENT_DATE - due_date) BETWEEN 8 AND 30), 0),
			COUNT(id) FILTER (WHERE due_date IS NOT NULL AND (CURRENT_DATE - due_date) > 30),
			COALESCE(SUM(remaining) FILTER (WHERE due_date IS NOT NULL AND (CURRENT_DATE - due_date) > 30), 0)
		FROM debts
		WHERE business_id = $1 AND status = 'open'
	`
	if err := r.pool.QueryRow(ctx, bucketQuery, businessID).Scan(
		&report.TotalOpenCount,
		&report.TotalOpenAmount,
		&report.Current.Count,
		&report.Current.Amount,
		&report.Overdue1To7Days.Count,
		&report.Overdue1To7Days.Amount,
		&report.Overdue8To30Days.Count,
		&report.Overdue8To30Days.Amount,
		&report.OverdueOver30Days.Count,
		&report.OverdueOver30Days.Amount,
	); err != nil {
		return nil, err
	}

	debtorsQuery := `
		SELECT
			d.customer_id,
			COALESCE(c.name, ''),
			COALESCE(c.phone, ''),
			COUNT(d.id),
			COALESCE(SUM(d.remaining), 0),
			COALESCE(SUM(CASE WHEN d.due_date IS NOT NULL AND d.due_date < CURRENT_DATE THEN d.remaining ELSE 0 END), 0)
		FROM debts d
		LEFT JOIN customers c ON d.customer_id = c.id
		WHERE d.business_id = $1 AND d.status = 'open'
		GROUP BY d.customer_id, c.name, c.phone
		ORDER BY SUM(d.remaining) DESC
		LIMIT 10
	`
	rows, err := r.pool.Query(ctx, debtorsQuery, businessID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var item model.TopDebtorItem
		if err := rows.Scan(
			&item.CustomerID,
			&item.CustomerName,
			&item.CustomerPhone,
			&item.OpenCount,
			&item.TotalDebt,
			&item.OverdueDebt,
		); err != nil {
			return nil, err
		}
		report.TopDebtors = append(report.TopDebtors, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return report, nil
}

func (r *reportRepository) GetCashierPerformance(ctx context.Context, businessID, startDate, endDate string) (*model.CashierPerformanceResponse, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	query := `
		SELECT
			COALESCE(t.cashier_id::text, ''),
			COALESCE(u.name, 'Tidak Diketahui'),
			COUNT(t.id) FILTER (WHERE t.status != 'void'),
			COUNT(t.id) FILTER (WHERE t.status = 'void'),
			COALESCE(SUM(t.total) FILTER (WHERE t.status != 'void'), 0)
		FROM transactions t
		LEFT JOIN users u ON t.cashier_id = u.id
		WHERE t.business_id = $1
		  AND DATE(t.created_at) >= $2::date
		  AND DATE(t.created_at) <= $3::date
		GROUP BY t.cashier_id, u.name
		ORDER BY COALESCE(SUM(t.total) FILTER (WHERE t.status != 'void'), 0) DESC
	`
	rows, err := r.pool.Query(ctx, query, businessID, startDate, endDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	cashiers := []model.CashierPerformanceItem{}
	for rows.Next() {
		var item model.CashierPerformanceItem
		if err := rows.Scan(
			&item.CashierID,
			&item.CashierName,
			&item.TotalTransactions,
			&item.VoidTransactions,
			&item.TotalSales,
		); err != nil {
			return nil, err
		}
		if item.TotalTransactions > 0 {
			item.AverageBasketSize = math.Round((item.TotalSales/float64(item.TotalTransactions))*100) / 100
		}
		cashiers = append(cashiers, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return &model.CashierPerformanceResponse{
		StartDate: startDate,
		EndDate:   endDate,
		Cashiers:  cashiers,
	}, nil
}

func (r *reportRepository) GetPaymentMethodAnalytics(ctx context.Context, businessID, startDate, endDate string) (*model.PaymentMethodAnalyticsResponse, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	query := `
		SELECT method, COALESCE(SUM(amount), 0), COUNT(*)
		FROM (
			SELECT tp.method AS method, tp.amount AS amount
			FROM transaction_payments tp
			JOIN transactions t ON tp.transaction_id = t.id
			WHERE t.business_id = $1
			  AND t.status != 'void'
			  AND DATE(tp.paid_at) >= $2::date
			  AND DATE(tp.paid_at) <= $3::date
			UNION ALL
			SELECT
				CASE
					WHEN t.payment_method IN ('cash', 'qris', 'transfer') THEN t.payment_method
					ELSE 'cash'
				END AS method,
				GREATEST(
					t.paid_amount - COALESCE((
						SELECT SUM(dp.amount)
						FROM debt_payments dp
						JOIN debts d ON dp.debt_id = d.id
						WHERE d.transaction_id = t.id
					), 0),
					0
				) AS amount
			FROM transactions t
			WHERE t.business_id = $1
			  AND t.status != 'void'
			  AND t.paid_amount > 0
			  AND DATE(t.created_at) >= $2::date
			  AND DATE(t.created_at) <= $3::date
			  AND NOT EXISTS (SELECT 1 FROM transaction_payments tp WHERE tp.transaction_id = t.id)
		) all_payments
		WHERE amount > 0
		GROUP BY method
		ORDER BY SUM(amount) DESC, method ASC
	`
	rows, err := r.pool.Query(ctx, query, businessID, startDate, endDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var methods []model.PaymentMethodAnalyticsItem
	var totalAmount float64
	for rows.Next() {
		var item model.PaymentMethodAnalyticsItem
		if err := rows.Scan(&item.Method, &item.TotalAmount, &item.PaymentCount); err != nil {
			return nil, err
		}
		totalAmount += item.TotalAmount
		methods = append(methods, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range methods {
		if totalAmount > 0 {
			methods[i].Percentage = math.Round(((methods[i].TotalAmount/totalAmount)*100)*100) / 100
		}
	}
	if methods == nil {
		methods = []model.PaymentMethodAnalyticsItem{}
	}

	return &model.PaymentMethodAnalyticsResponse{
		StartDate:   startDate,
		EndDate:     endDate,
		TotalAmount: totalAmount,
		Methods:     methods,
	}, nil
}

func (r *reportRepository) GetInventoryValuation(ctx context.Context, businessID string) (*model.InventoryValuationResponse, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	query := `
		SELECT
			p.id,
			COALESCE(c.name, ''),
			p.name,
			COALESCE(p.sku, ''),
			p.unit,
			p.stock,
			p.min_stock,
			p.cost_price,
			p.price,
			p.track_stock
		FROM products p
		LEFT JOIN categories c ON p.category_id = c.id
		WHERE p.business_id = $1 AND p.is_active = true
		ORDER BY (p.stock * p.cost_price) DESC, p.name ASC
	`
	rows, err := r.pool.Query(ctx, query, businessID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	resp := &model.InventoryValuationResponse{
		Items: []model.InventoryValuationItem{},
	}

	for rows.Next() {
		var item model.InventoryValuationItem
		var trackStock bool
		if err := rows.Scan(
			&item.ProductID,
			&item.CategoryName,
			&item.ProductName,
			&item.SKU,
			&item.Unit,
			&item.Stock,
			&item.MinStock,
			&item.CostPrice,
			&item.Price,
			&trackStock,
		); err != nil {
			return nil, err
		}

		resp.TotalProducts++
		if trackStock {
			item.InventoryValue = roundMoney(item.Stock * item.CostPrice)
			item.PotentialSales = roundMoney(item.Stock * item.Price)
			item.IsLowStock = item.Stock <= item.MinStock
			resp.TotalTrackedUnits = roundMoney(resp.TotalTrackedUnits + item.Stock)
			resp.TotalInventoryCost = roundMoney(resp.TotalInventoryCost + item.InventoryValue)
			resp.TotalPotentialSales = roundMoney(resp.TotalPotentialSales + item.PotentialSales)
			if item.IsLowStock {
				resp.LowStockCount++
			}
			if item.Stock <= 0 {
				resp.OutOfStockCount++
			}
		}
		resp.Items = append(resp.Items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	resp.PotentialMargin = roundMoney(resp.TotalPotentialSales - resp.TotalInventoryCost)

	lossQuery := `
		SELECT COALESCE(SUM(CASE WHEN so.difference < 0 THEN ABS(so.difference) * COALESCE(p.cost_price, 0) ELSE 0 END), 0)
		FROM stock_opnames so
		LEFT JOIN products p ON so.product_id = p.id
		WHERE so.business_id = $1
	`
	if err := r.pool.QueryRow(ctx, lossQuery, businessID).Scan(&resp.TotalOpnameLoss); err != nil {
		return nil, err
	}
	resp.TotalOpnameLoss = roundMoney(resp.TotalOpnameLoss)

	return resp, nil
}

func (r *reportRepository) GetOwnerDashboard(ctx context.Context, businessID string) (*model.OwnerDashboardResponse, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	now := time.Now()
	today, err := r.GetDailyReport(ctx, businessID, now.Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	thisMonth, err := r.GetMonthlyReport(ctx, businessID, now.Format("2006-01"))
	if err != nil {
		return nil, err
	}
	topProducts, err := r.GetTopProducts(ctx, businessID, 5)
	if err != nil {
		return nil, err
	}

	dash := &model.OwnerDashboardResponse{
		Today:       *today,
		ThisMonth:   *thisMonth,
		TopProducts: topProducts,
	}

	debtQuery := `
		SELECT
			COUNT(id),
			COUNT(id) FILTER (WHERE due_date IS NOT NULL AND due_date < CURRENT_DATE),
			COALESCE(SUM(CASE WHEN due_date IS NOT NULL AND due_date < CURRENT_DATE THEN remaining ELSE 0 END), 0)
		FROM debts
		WHERE business_id = $1 AND status = 'open'
	`
	if err := r.pool.QueryRow(ctx, debtQuery, businessID).Scan(
		&dash.OpenDebtsCount,
		&dash.OverdueDebtsCount,
		&dash.OverdueDebtsAmount,
	); err != nil {
		return nil, err
	}

	invQuery := `
		SELECT
			COUNT(id),
			COUNT(id) FILTER (WHERE track_stock = true AND stock <= min_stock),
			COUNT(id) FILTER (WHERE track_stock = true AND stock <= 0),
			COALESCE(SUM(CASE WHEN track_stock = true THEN stock * cost_price ELSE 0 END), 0)
		FROM products
		WHERE business_id = $1 AND is_active = true
	`
	if err := r.pool.QueryRow(ctx, invQuery, businessID).Scan(
		&dash.TotalProducts,
		&dash.LowStockCount,
		&dash.OutOfStockCount,
		&dash.InventoryCostValue,
	); err != nil {
		return nil, err
	}
	dash.InventoryCostValue = roundMoney(dash.InventoryCostValue)

	shiftQuery := `SELECT COUNT(id) FROM cashier_shifts WHERE business_id = $1 AND status = 'open'`
	if err := r.pool.QueryRow(ctx, shiftQuery, businessID).Scan(&dash.ActiveShiftsCount); err != nil {
		return nil, err
	}

	return dash, nil
}

func (r *reportRepository) GetPurchasesForExport(ctx context.Context, businessID, startDate, endDate, supplierID string) ([]model.StockPurchase, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	query := `
		SELECT sp.id, sp.business_id, sp.supplier_id, s.name, sp.product_id, p.name,
		       sp.qty, sp.purchase_price, sp.total_price, sp.note, sp.created_by, sp.created_at
		FROM stock_purchases sp
		JOIN suppliers s ON sp.supplier_id = s.id
		JOIN products p ON sp.product_id = p.id
		WHERE sp.business_id = $1
		  AND DATE(sp.created_at) >= $2::date
		  AND DATE(sp.created_at) <= $3::date
	`
	args := []any{businessID, startDate, endDate}
	if supplierID != "" {
		query += " AND sp.supplier_id = $4"
		args = append(args, supplierID)
	}
	query += " ORDER BY sp.created_at ASC"

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []model.StockPurchase
	for rows.Next() {
		var sp model.StockPurchase
		if err := rows.Scan(
			&sp.ID, &sp.BusinessID, &sp.SupplierID, &sp.SupplierName, &sp.ProductID, &sp.ProductName,
			&sp.Qty, &sp.PurchasePrice, &sp.TotalPrice, &sp.Note, &sp.CreatedBy, &sp.CreatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, sp)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if list == nil {
		list = []model.StockPurchase{}
	}
	return list, nil
}
