package model

import "time"

type AdminOverviewResponse struct {
	TotalBusinesses    int     `json:"total_businesses"`
	ActiveBusinesses   int     `json:"active_businesses"`
	InactiveBusinesses int     `json:"inactive_businesses"`
	TotalUsers         int     `json:"total_users"`
	TotalOwners        int     `json:"total_owners"`
	TotalCashiers      int     `json:"total_cashiers"`
	TotalTransactions  int     `json:"total_transactions"`
	TotalGrossSales    float64 `json:"total_gross_sales"`
}

type AdminBusinessItem struct {
	ID           string    `json:"id"`
	OwnerID      string    `json:"owner_id"`
	OwnerName    string    `json:"owner_name"`
	OwnerEmail   string    `json:"owner_email"`
	Name         string    `json:"name"`
	BusinessType string    `json:"business_type"`
	Address      string    `json:"address"`
	Phone        string    `json:"phone"`
	IsActive     bool      `json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
}

type AdminUpdateStatusRequest struct {
	IsActive bool `json:"is_active"`
}

type AdminBusinessFilter struct {
	Active *bool
	Search string
}

type AdminUserFilter struct {
	Role   string
	Active *bool
	Search string
}
