package model

import "time"

type Supplier struct {
	ID         string    `json:"id"`
	BusinessID string    `json:"business_id"`
	Name       string    `json:"name"`
	Phone      *string   `json:"phone"`
	Address    *string   `json:"address"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type CreateSupplierRequest struct {
	Name    string  `json:"name"`
	Phone   *string `json:"phone"`
	Address *string `json:"address"`
}

type UpdateSupplierRequest struct {
	Name    string  `json:"name"`
	Phone   *string `json:"phone"`
	Address *string `json:"address"`
}

type SupplierSummary struct {
	Supplier            Supplier        `json:"supplier"`
	TotalOrders         int             `json:"total_orders"`
	TotalPurchasedQty   float64         `json:"total_purchased_qty"`
	TotalPurchaseAmount float64         `json:"total_purchase_amount"`
	RecentPurchases     []StockPurchase `json:"recent_purchases"`
}
