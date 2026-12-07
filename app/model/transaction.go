package model

import "time"

type Transaction struct {
	ID              string               `json:"id"`
	BusinessID      string               `json:"business_id"`
	InvoiceNo       string               `json:"invoice_no"`
	CashierID       *string              `json:"cashier_id,omitempty"`
	CustomerID      *string              `json:"customer_id,omitempty"`
	Subtotal        float64              `json:"subtotal"`
	Discount        float64              `json:"discount"`
	DiscountPercent float64              `json:"discount_percent,omitempty"`
	Total           float64              `json:"total"`
	PaidAmount      float64              `json:"paid_amount"`
	ChangeAmount    float64              `json:"change_amount"`
	PaymentMethod   string               `json:"payment_method"`
	Status          string               `json:"status"`
	Note            string               `json:"note"`
	Items           []TransactionItem    `json:"items,omitempty"`
	Payments        []TransactionPayment `json:"payments,omitempty"`
	CreatedAt       time.Time            `json:"created_at"`
}

type TransactionItem struct {
	ID            string  `json:"id"`
	TransactionID string  `json:"transaction_id"`
	ProductID     *string `json:"product_id,omitempty"`
	VariantID     *string `json:"variant_id,omitempty"`
	ProductName   string  `json:"product_name"`
	Qty           float64 `json:"qty"`
	Price         float64 `json:"price"`
	CostPrice     float64 `json:"cost_price"`
	Subtotal      float64 `json:"subtotal"`
}

type TransactionPayment struct {
	ID            string    `json:"id"`
	TransactionID string    `json:"transaction_id"`
	Method        string    `json:"method"`
	Amount        float64   `json:"amount"`
	ReferenceNo   string    `json:"reference_no,omitempty"`
	Note          string    `json:"note,omitempty"`
	PaidAt        time.Time `json:"paid_at"`
}

type CheckoutItemRequest struct {
	ProductID *string `json:"product_id"`
	VariantID *string `json:"variant_id"`
	Qty       float64 `json:"qty"`
}

type PaymentItemRequest struct {
	Method      string  `json:"method"`
	Amount      float64 `json:"amount"`
	ReferenceNo string  `json:"reference_no"`
	Note        string  `json:"note"`
}

type CreateTransactionRequest struct {
	CustomerID      *string               `json:"customer_id"`
	Items           []CheckoutItemRequest `json:"items"`
	Discount        float64               `json:"discount"`
	DiscountPercent float64               `json:"discount_percent"`
	PaidAmount      float64               `json:"paid_amount"`
	PaymentMethod   string                `json:"payment_method"`
	Payments        []PaymentItemRequest  `json:"payments"`
	Note            string                `json:"note"`
	DueDate         *string               `json:"due_date"`
}

type TransactionPreviewResponse struct {
	Items           []TransactionItem    `json:"items"`
	Subtotal        float64              `json:"subtotal"`
	Discount        float64              `json:"discount"`
	DiscountPercent float64              `json:"discount_percent"`
	Total           float64              `json:"total"`
	PaidAmount      float64              `json:"paid_amount"`
	ChangeAmount    float64              `json:"change_amount"`
	RemainingDebt   float64              `json:"remaining_debt"`
	PaymentMethod   string               `json:"payment_method"`
	EstimatedStatus string               `json:"estimated_status"`
	Payments        []TransactionPayment `json:"payments"`
}

type TransactionFilter struct {
	Status        string
	Date          string
	StartDate     string
	EndDate       string
	PaymentMethod string
	Search        string
	CustomerID    string
	CashierID     string
	Page          int
	Limit         int
}

type TransactionListResult struct {
	Transactions []Transaction
	TotalCount   int
	Page         int
	Limit        int
}

type ReceiptDebtInfo struct {
	DebtID      string  `json:"debt_id"`
	Remaining   float64 `json:"remaining"`
	DueDate     *string `json:"due_date,omitempty"`
	Status      string  `json:"status"`
	IsOverdue   bool    `json:"is_overdue"`
	DaysOverdue int     `json:"days_overdue"`
}

type TransactionReceipt struct {
	BusinessName    string               `json:"business_name"`
	BusinessAddress string               `json:"business_address,omitempty"`
	BusinessPhone   string               `json:"business_phone,omitempty"`
	TransactionID   string               `json:"transaction_id"`
	InvoiceNo       string               `json:"invoice_no"`
	CreatedAt       time.Time            `json:"created_at"`
	CashierName     string               `json:"cashier_name,omitempty"`
	CustomerName    string               `json:"customer_name,omitempty"`
	CustomerPhone   string               `json:"customer_phone,omitempty"`
	Items           []TransactionItem    `json:"items"`
	Subtotal        float64              `json:"subtotal"`
	Discount        float64              `json:"discount"`
	Total           float64              `json:"total"`
	PaidAmount      float64              `json:"paid_amount"`
	ChangeAmount    float64              `json:"change_amount"`
	PaymentMethod   string               `json:"payment_method"`
	Payments        []TransactionPayment `json:"payments"`
	Status          string               `json:"status"`
	Note            string               `json:"note,omitempty"`
	Debt            *ReceiptDebtInfo     `json:"debt,omitempty"`
}

type CashierShift struct {
	ID                string     `json:"id"`
	BusinessID        string     `json:"business_id"`
	CashierID         string     `json:"cashier_id"`
	CashierName       string     `json:"cashier_name,omitempty"`
	OpeningCash       float64    `json:"opening_cash"`
	CashSalesIn       float64    `json:"cash_sales_in"`
	CashDebtCollected float64    `json:"cash_debt_collected"`
	TotalChangeGiven  float64    `json:"total_change_given"`
	TotalExpenses     float64    `json:"total_expenses"`
	ExpectedCash      float64    `json:"expected_cash"`
	ActualCash        *float64   `json:"actual_cash,omitempty"`
	CashDifference    *float64   `json:"cash_difference,omitempty"`
	Status            string     `json:"status"`
	Note              string     `json:"note,omitempty"`
	OpenedAt          time.Time  `json:"opened_at"`
	ClosedAt          *time.Time `json:"closed_at,omitempty"`
}

type OpenShiftRequest struct {
	OpeningCash float64 `json:"opening_cash"`
	Note        string  `json:"note"`
}

type CloseShiftRequest struct {
	ActualCash float64 `json:"actual_cash"`
	Note       string  `json:"note"`
}

type ShiftFilter struct {
	Status    string
	CashierID string
}
