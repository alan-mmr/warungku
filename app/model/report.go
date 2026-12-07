package model

import "time"

type DailyReportResponse struct {
	Date              string  `json:"date"`
	TotalGrossSales   float64 `json:"total_gross_sales"`
	TotalTransactions int     `json:"total_transactions"`
	GrossProfit       float64 `json:"gross_profit"`
	TotalExpenses     float64 `json:"total_expenses"`
	NetProfit         float64 `json:"net_profit"`
}

type MonthlyReportResponse struct {
	Month             string  `json:"month"`
	TotalGrossSales   float64 `json:"total_gross_sales"`
	TotalTransactions int     `json:"total_transactions"`
	GrossProfit       float64 `json:"gross_profit"`
	TotalExpenses     float64 `json:"total_expenses"`
	NetProfit         float64 `json:"net_profit"`
	TotalUnpaidDebt   float64 `json:"total_unpaid_debt"`
}

type TopProductItem struct {
	ProductID   string  `json:"product_id"`
	ProductName string  `json:"product_name"`
	TotalQty    float64 `json:"total_qty"`
	TotalSales  float64 `json:"total_sales"`
}

type FinancialSummary struct {
	StartDate         string  `json:"start_date"`
	EndDate           string  `json:"end_date"`
	TotalTransactions int     `json:"total_transactions"`
	TotalSubtotal     float64 `json:"total_subtotal"`
	TotalDiscount     float64 `json:"total_discount"`
	TotalGrossSales   float64 `json:"total_gross_sales"`
	TotalCOGS         float64 `json:"total_cogs"`
	GrossProfit       float64 `json:"gross_profit"`
	TotalExpenses     float64 `json:"total_expenses"`
	NetProfit         float64 `json:"net_profit"`
	TotalUnpaidDebt   float64 `json:"total_unpaid_debt"`
	TotalOverdueDebt  float64 `json:"total_overdue_debt"`
}

type TransactionExportRow struct {
	InvoiceNo      string    `json:"invoice_no"`
	CreatedAt      time.Time `json:"created_at"`
	CashierName    string    `json:"cashier_name"`
	CustomerName   string    `json:"customer_name"`
	PaymentMethod  string    `json:"payment_method"`
	PaymentDetails string    `json:"payment_details"`
	Status         string    `json:"status"`
	Subtotal       float64   `json:"subtotal"`
	Discount       float64   `json:"discount"`
	Total          float64   `json:"total"`
	PaidAmount     float64   `json:"paid_amount"`
	COGS           float64   `json:"cogs"`
	GrossProfit    float64   `json:"gross_profit"`
	Note           string    `json:"note"`
}

type FinancialExportData struct {
	Summary      FinancialSummary       `json:"summary"`
	Transactions []TransactionExportRow `json:"transactions"`
}

type PaymentMethodBreakdown struct {
	Method            string  `json:"method"`
	SalesAmount       float64 `json:"sales_amount"`
	DebtPaymentAmount float64 `json:"debt_payment_amount"`
	TotalIn           float64 `json:"total_in"`
	PaymentCount      int     `json:"payment_count"`
}

type CashierSummaryResponse struct {
	Date               string                   `json:"date"`
	TotalTransactions  int                      `json:"total_transactions"`
	VoidTransactions   int                      `json:"void_transactions"`
	TotalSales         float64                  `json:"total_sales"`
	TotalSalesPaid     float64                  `json:"total_sales_paid"`
	TotalChangeGiven   float64                  `json:"total_change_given"`
	TotalDebtCreated   float64                  `json:"total_debt_created"`
	TotalDebtCollected float64                  `json:"total_debt_collected"`
	TotalExpenses      float64                  `json:"total_expenses"`
	TotalCashIn        float64                  `json:"total_cash_in"`
	EstimatedCashNet   float64                  `json:"estimated_cash_net"`
	ByMethod           []PaymentMethodBreakdown `json:"by_method"`
}

type ExpenseCategoryBreakdown struct {
	Category    string  `json:"category"`
	TotalAmount float64 `json:"total_amount"`
	Count       int     `json:"count"`
}

type DailyTrendItem struct {
	Date              string  `json:"date"`
	TotalTransactions int     `json:"total_transactions"`
	TotalSales        float64 `json:"total_sales"`
	GrossProfit       float64 `json:"gross_profit"`
	TotalExpenses     float64 `json:"total_expenses"`
	NetProfit         float64 `json:"net_profit"`
}

type DynamicFinancialReportResponse struct {
	Summary            FinancialSummary           `json:"summary"`
	ExpensesByCategory []ExpenseCategoryBreakdown `json:"expenses_by_category"`
	DailyTrend         []DailyTrendItem           `json:"daily_trend"`
}

type DebtAgingBucket struct {
	Count  int     `json:"count"`
	Amount float64 `json:"amount"`
}

type TopDebtorItem struct {
	CustomerID    string  `json:"customer_id"`
	CustomerName  string  `json:"customer_name"`
	CustomerPhone string  `json:"customer_phone,omitempty"`
	OpenCount     int     `json:"open_count"`
	TotalDebt     float64 `json:"total_debt"`
	OverdueDebt   float64 `json:"overdue_debt"`
}

type DebtAgingReportResponse struct {
	TotalOpenCount    int             `json:"total_open_count"`
	TotalOpenAmount   float64         `json:"total_open_amount"`
	Current           DebtAgingBucket `json:"current"`
	Overdue1To7Days   DebtAgingBucket `json:"overdue_1_7_days"`
	Overdue8To30Days  DebtAgingBucket `json:"overdue_8_30_days"`
	OverdueOver30Days DebtAgingBucket `json:"overdue_over_30_days"`
	TopDebtors        []TopDebtorItem `json:"top_debtors"`
}

type CashierPerformanceItem struct {
	CashierID         string  `json:"cashier_id"`
	CashierName       string  `json:"cashier_name"`
	TotalTransactions int     `json:"total_transactions"`
	VoidTransactions  int     `json:"void_transactions"`
	TotalSales        float64 `json:"total_sales"`
	AverageBasketSize float64 `json:"average_basket_size"`
}

type CashierPerformanceResponse struct {
	StartDate string                   `json:"start_date"`
	EndDate   string                   `json:"end_date"`
	Cashiers  []CashierPerformanceItem `json:"cashiers"`
}

type PaymentMethodAnalyticsItem struct {
	Method       string  `json:"method"`
	TotalAmount  float64 `json:"total_amount"`
	PaymentCount int     `json:"payment_count"`
	Percentage   float64 `json:"percentage"`
}

type PaymentMethodAnalyticsResponse struct {
	StartDate   string                       `json:"start_date"`
	EndDate     string                       `json:"end_date"`
	TotalAmount float64                      `json:"total_amount"`
	Methods     []PaymentMethodAnalyticsItem `json:"methods"`
}
