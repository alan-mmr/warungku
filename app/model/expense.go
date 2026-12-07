package model

import "time"

type Expense struct {
	ID         string    `json:"id"`
	BusinessID string    `json:"business_id"`
	Category   string    `json:"category"`
	Amount     float64   `json:"amount"`
	Note       string    `json:"note"`
	SpentAt    time.Time `json:"spent_at"`
	CreatedBy  *string   `json:"created_by,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

type CreateExpenseRequest struct {
	Category string  `json:"category"`
	Amount   float64 `json:"amount"`
	Note     string  `json:"note"`
	SpentAt  *string `json:"spent_at"`
}

type ExpenseFilter struct {
	Category  string
	Date      string
	Month     string
	StartDate string
	EndDate   string
}

type ExpenseCategorySummaryItem struct {
	Category    string  `json:"category"`
	TotalAmount float64 `json:"total_amount"`
	Count       int     `json:"count"`
	Percentage  float64 `json:"percentage"`
}

type ExpenseSummaryResponse struct {
	StartDate   string                       `json:"start_date"`
	EndDate     string                       `json:"end_date"`
	TotalCount  int                          `json:"total_count"`
	TotalAmount float64                      `json:"total_amount"`
	ByCategory  []ExpenseCategorySummaryItem `json:"by_category"`
}
