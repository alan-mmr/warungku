package model

import "time"

type StockOpname struct {
	ID            string    `json:"id"`
	BusinessID    string    `json:"business_id"`
	ProductID     string    `json:"product_id"`
	ProductName   string    `json:"product_name"`
	SystemStock   float64   `json:"system_stock"`
	PhysicalStock float64   `json:"physical_stock"`
	Difference    float64   `json:"difference"`
	Reason        string    `json:"reason"`
	Notes         *string   `json:"notes"`
	CreatedBy     *string   `json:"created_by"`
	CreatedAt     time.Time `json:"created_at"`
}

type CreateStockOpnameRequest struct {
	ProductID     string  `json:"product_id"`
	PhysicalStock float64 `json:"physical_stock"`
	Reason        string  `json:"reason"`
	Notes         *string `json:"notes"`
}

type OpnameReasonBreakdown struct {
	Reason        string  `json:"reason"`
	Count         int     `json:"count"`
	TotalDiffQty  float64 `json:"total_diff_qty"`
	EstimatedLoss float64 `json:"estimated_loss"`
}

type StockOpnameSummary struct {
	TotalOpnames       int                     `json:"total_opnames"`
	TotalShortageCount int                     `json:"total_shortage_count"`
	TotalSurplusCount  int                     `json:"total_surplus_count"`
	TotalEstimatedLoss float64                 `json:"total_estimated_loss"`
	ByReason           []OpnameReasonBreakdown `json:"by_reason"`
}
