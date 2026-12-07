package model

import "time"

type Debt struct {
	ID            string        `json:"id"`
	BusinessID    string        `json:"business_id"`
	CustomerID    string        `json:"customer_id"`
	CustomerName  string        `json:"customer_name,omitempty"`
	CustomerPhone string        `json:"customer_phone,omitempty"`
	TransactionID string        `json:"transaction_id"`
	InvoiceNo     string        `json:"invoice_no,omitempty"`
	Amount        float64       `json:"amount"`
	Remaining     float64       `json:"remaining"`
	DueDate       *string       `json:"due_date,omitempty"`
	IsOverdue     bool          `json:"is_overdue"`
	DaysOverdue   int           `json:"days_overdue"`
	Status        string        `json:"status"`
	Payments      []DebtPayment `json:"payments,omitempty"`
	CreatedAt     time.Time     `json:"created_at"`
}

type DebtPayment struct {
	ID         string    `json:"id"`
	DebtID     string    `json:"debt_id"`
	Amount     float64   `json:"amount"`
	Method     string    `json:"method"`
	Note       string    `json:"note"`
	ReceivedBy *string   `json:"received_by,omitempty"`
	PaidAt     time.Time `json:"paid_at"`
}

type PayDebtRequest struct {
	Amount float64 `json:"amount"`
	Method string  `json:"method"`
	Note   string  `json:"note"`
}

type UpdateDebtDueDateRequest struct {
	DueDate *string `json:"due_date"`
}

type DebtFilter struct {
	Status      string
	CustomerID  string
	OverdueOnly bool
	DueBefore   string
	DueAfter    string
}

type DebtSummary struct {
	TotalOpenCount         int     `json:"total_open_count"`
	TotalRemainingAmount   float64 `json:"total_remaining_amount"`
	OverdueCount           int     `json:"overdue_count"`
	TotalOverdueAmount     float64 `json:"total_overdue_amount"`
	OverdueCustomersCount  int     `json:"overdue_customers_count"`
	DueWithinDays          int     `json:"due_within_days"`
	UpcomingDueCount       int     `json:"upcoming_due_count"`
	TotalUpcomingDueAmount float64 `json:"total_upcoming_due_amount"`
	UpcomingDueDebts       []Debt  `json:"upcoming_due_debts"`
}

type DebtReminder struct {
	DebtID        string  `json:"debt_id"`
	InvoiceNo     string  `json:"invoice_no"`
	BusinessName  string  `json:"business_name"`
	CustomerName  string  `json:"customer_name"`
	CustomerPhone string  `json:"customer_phone,omitempty"`
	Remaining     float64 `json:"remaining"`
	DueDate       *string `json:"due_date,omitempty"`
	IsOverdue     bool    `json:"is_overdue"`
	DaysOverdue   int     `json:"days_overdue"`
	Status        string  `json:"status"`
	Message       string  `json:"message"`
	WhatsAppURL   string  `json:"whatsapp_url,omitempty"`
}
