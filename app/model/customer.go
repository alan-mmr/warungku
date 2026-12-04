package model

import "time"

type Customer struct {
	ID         string    `json:"id"`
	BusinessID string    `json:"business_id"`
	Name       string    `json:"name"`
	Phone      *string   `json:"phone,omitempty"`
	Note       *string   `json:"note,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

type CreateCustomerRequest struct {
	Name  string  `json:"name"`
	Phone *string `json:"phone"`
	Note  *string `json:"note"`
}

type UpdateCustomerRequest struct {
	Name  string  `json:"name"`
	Phone *string `json:"phone"`
	Note  *string `json:"note"`
}

type CustomerSummary struct {
	Customer           Customer      `json:"customer"`
	TotalTransactions  int           `json:"total_transactions"`
	TotalSpent         float64       `json:"total_spent"`
	OpenDebtsCount     int           `json:"open_debts_count"`
	TotalRemainingDebt float64       `json:"total_remaining_debt"`
	OverdueDebtsCount  int           `json:"overdue_debts_count"`
	TotalOverdueDebt   float64       `json:"total_overdue_debt"`
	RecentTransactions []Transaction `json:"recent_transactions"`
	ActiveDebts        []Debt        `json:"active_debts"`
}
