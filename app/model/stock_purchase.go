package model

import "time"

type StockPurchase struct {
	ID            string    `json:"id"`
	BusinessID    string    `json:"business_id"`
	SupplierID    string    `json:"supplier_id"`
	SupplierName  string    `json:"supplier_name"`
	ProductID     string    `json:"product_id"`
	ProductName   string    `json:"product_name"`
	Qty           float64   `json:"qty"`
	PurchasePrice float64   `json:"purchase_price"`
	TotalPrice    float64   `json:"total_price"`
	Note          *string   `json:"note"`
	CreatedBy     *string   `json:"created_by"`
	CreatedAt     time.Time `json:"created_at"`
}

type CreateStockPurchaseRequest struct {
	SupplierID    string  `json:"supplier_id"`
	ProductID     string  `json:"product_id"`
	Qty           float64 `json:"qty"`
	PurchasePrice float64 `json:"purchase_price"`
	Note          *string `json:"note"`
}
