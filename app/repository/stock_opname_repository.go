package repository

import (
	"context"
	"errors"

	"warungku/app/model"
	"warungku/helper"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type StockOpnameRepository interface {
	Create(ctx context.Context, businessID string, req model.CreateStockOpnameRequest, systemStock, difference float64, createdBy string) (*model.StockOpname, error)
	FindAllByBusiness(ctx context.Context, businessID string) ([]model.StockOpname, error)
	GetProductStock(ctx context.Context, businessID, productID string) (float64, error)
}

type stockOpnameRepository struct {
	pool *pgxpool.Pool
}

func NewStockOpnameRepository(pool *pgxpool.Pool) StockOpnameRepository {
	return &stockOpnameRepository{pool: pool}
}

func (r *stockOpnameRepository) findByID(ctx context.Context, businessID, id string) (*model.StockOpname, error) {
	query := `
		SELECT so.id, so.business_id, so.product_id, p.name, so.system_stock, so.physical_stock,
		       so.difference, so.reason, so.notes, so.created_by, so.created_at
		FROM stock_opnames so
		JOIN products p ON so.product_id = p.id
		WHERE so.id = $1 AND so.business_id = $2
	`
	var so model.StockOpname
	err := r.pool.QueryRow(ctx, query, id, businessID).Scan(
		&so.ID, &so.BusinessID, &so.ProductID, &so.ProductName, &so.SystemStock, &so.PhysicalStock,
		&so.Difference, &so.Reason, &so.Notes, &so.CreatedBy, &so.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, helper.ErrNotFound
		}
		return nil, err
	}
	return &so, nil
}

func (r *stockOpnameRepository) Create(ctx context.Context, businessID string, req model.CreateStockOpnameRequest, systemStock, difference float64, createdBy string) (*model.StockOpname, error) {
	insertQuery := `
		INSERT INTO stock_opnames (business_id, product_id, system_stock, physical_stock, difference, reason, notes, created_by, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW())
		RETURNING id
	`
	var id string
	err := r.pool.QueryRow(ctx, insertQuery,
		businessID, req.ProductID, systemStock, req.PhysicalStock, difference, req.Reason, req.Notes, createdBy,
	).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.findByID(ctx, businessID, id)
}

func (r *stockOpnameRepository) FindAllByBusiness(ctx context.Context, businessID string) ([]model.StockOpname, error) {
	query := `
		SELECT so.id, so.business_id, so.product_id, p.name, so.system_stock, so.physical_stock,
		       so.difference, so.reason, so.notes, so.created_by, so.created_at
		FROM stock_opnames so
		JOIN products p ON so.product_id = p.id
		WHERE so.business_id = $1
		ORDER BY so.created_at DESC
	`
	rows, err := r.pool.Query(ctx, query, businessID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []model.StockOpname
	for rows.Next() {
		var so model.StockOpname
		if err := rows.Scan(
			&so.ID, &so.BusinessID, &so.ProductID, &so.ProductName, &so.SystemStock, &so.PhysicalStock,
			&so.Difference, &so.Reason, &so.Notes, &so.CreatedBy, &so.CreatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, so)
	}
	return list, nil
}

func (r *stockOpnameRepository) GetProductStock(ctx context.Context, businessID, productID string) (float64, error) {
	var stock float64
	err := r.pool.QueryRow(ctx,
		"SELECT stock FROM products WHERE id = $1 AND business_id = $2 AND is_active = true",
		productID, businessID,
	).Scan(&stock)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, helper.ErrNotFound
		}
		return 0, err
	}
	return stock, nil
}
