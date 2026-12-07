package repository

import (
	"context"
	"errors"
	"fmt"

	"warungku/app/model"
	"warungku/helper"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type StockPurchaseRepository interface {
	Create(ctx context.Context, businessID string, req model.CreateStockPurchaseRequest, totalPrice float64, createdBy string) (*model.StockPurchase, error)
	FindByID(ctx context.Context, businessID, id string) (*model.StockPurchase, error)
	FindAllByBusiness(ctx context.Context, businessID string) ([]model.StockPurchase, error)
	FindFiltered(ctx context.Context, businessID, supplierID, productID string) ([]model.StockPurchase, error)
	Delete(ctx context.Context, businessID, id string) error
}

type stockPurchaseRepository struct {
	pool *pgxpool.Pool
}

func NewStockPurchaseRepository(pool *pgxpool.Pool) StockPurchaseRepository {
	return &stockPurchaseRepository{pool: pool}
}

func (r *stockPurchaseRepository) FindByID(ctx context.Context, businessID, id string) (*model.StockPurchase, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}
	return r.findByID(ctx, businessID, id)
}

func (r *stockPurchaseRepository) findByID(ctx context.Context, businessID, id string) (*model.StockPurchase, error) {
	query := `
		SELECT sp.id, sp.business_id, sp.supplier_id, s.name, sp.product_id, p.name,
		       sp.qty, sp.purchase_price, sp.total_price, sp.note, sp.created_by, sp.created_at
		FROM stock_purchases sp
		JOIN suppliers s ON sp.supplier_id = s.id
		JOIN products p ON sp.product_id = p.id
		WHERE sp.id = $1 AND sp.business_id = $2
	`
	var sp model.StockPurchase
	err := r.pool.QueryRow(ctx, query, id, businessID).Scan(
		&sp.ID, &sp.BusinessID, &sp.SupplierID, &sp.SupplierName, &sp.ProductID, &sp.ProductName,
		&sp.Qty, &sp.PurchasePrice, &sp.TotalPrice, &sp.Note, &sp.CreatedBy, &sp.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, helper.ErrNotFound
		}
		return nil, err
	}
	return &sp, nil
}

func (r *stockPurchaseRepository) Create(ctx context.Context, businessID string, req model.CreateStockPurchaseRequest, totalPrice float64, createdBy string) (*model.StockPurchase, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	var productExists bool
	if err := r.pool.QueryRow(
		ctx,
		"SELECT EXISTS(SELECT 1 FROM products WHERE id = $1 AND business_id = $2 AND is_active = true)",
		req.ProductID, businessID,
	).Scan(&productExists); err != nil {
		return nil, err
	}
	if !productExists {
		return nil, fmt.Errorf("%w: produk tidak ditemukan atau tidak aktif pada bisnis ini", helper.ErrNotFound)
	}

	insertQuery := `
		INSERT INTO stock_purchases (business_id, supplier_id, product_id, qty, purchase_price, total_price, note, created_by, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW())
		RETURNING id
	`
	var id string
	err := r.pool.QueryRow(ctx, insertQuery,
		businessID, req.SupplierID, req.ProductID, req.Qty, req.PurchasePrice, totalPrice, req.Note, nullableUUIDParam(createdBy),
	).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.findByID(ctx, businessID, id)
}

func (r *stockPurchaseRepository) FindAllByBusiness(ctx context.Context, businessID string) ([]model.StockPurchase, error) {
	return r.FindFiltered(ctx, businessID, "", "")
}

func (r *stockPurchaseRepository) FindFiltered(ctx context.Context, businessID, supplierID, productID string) ([]model.StockPurchase, error) {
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
	`
	args := []any{businessID}
	argIdx := 2
	if supplierID != "" {
		query += fmt.Sprintf(" AND sp.supplier_id = $%d", argIdx)
		args = append(args, supplierID)
		argIdx++
	}
	if productID != "" {
		query += fmt.Sprintf(" AND sp.product_id = $%d", argIdx)
		args = append(args, productID)
		argIdx++
	}
	query += " ORDER BY sp.created_at DESC"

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

	return list, nil
}

func (r *stockPurchaseRepository) Delete(ctx context.Context, businessID, id string) error {
	if r.pool == nil {
		return helper.ErrInternalServer
	}

	tag, err := r.pool.Exec(ctx, "DELETE FROM stock_purchases WHERE id = $1 AND business_id = $2", id, businessID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return helper.ErrNotFound
	}
	return nil
}
