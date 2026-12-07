package repository

import (
	"context"
	"errors"

	"warungku/app/model"
	"warungku/helper"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type SupplierRepository interface {
	Create(ctx context.Context, businessID string, req model.CreateSupplierRequest) (*model.Supplier, error)
	FindByID(ctx context.Context, businessID, id string) (*model.Supplier, error)
	FindAllByBusiness(ctx context.Context, businessID string) ([]model.Supplier, error)
	SearchByBusiness(ctx context.Context, businessID, search string) ([]model.Supplier, error)
	GetSummary(ctx context.Context, businessID, id string) (*model.SupplierSummary, error)
	Update(ctx context.Context, businessID, id string, req model.UpdateSupplierRequest) (*model.Supplier, error)
	Delete(ctx context.Context, businessID, id string) error
}

type supplierRepository struct {
	pool *pgxpool.Pool
}

func NewSupplierRepository(pool *pgxpool.Pool) SupplierRepository {
	return &supplierRepository{pool: pool}
}

func (r *supplierRepository) Create(ctx context.Context, businessID string, req model.CreateSupplierRequest) (*model.Supplier, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	query := `
		INSERT INTO suppliers (business_id, name, phone, address, created_at, updated_at)
		VALUES ($1, $2, $3, $4, NOW(), NOW())
		RETURNING id, business_id, name, phone, address, created_at, updated_at
	`
	var s model.Supplier
	err := r.pool.QueryRow(ctx, query, businessID, req.Name, req.Phone, req.Address).Scan(
		&s.ID, &s.BusinessID, &s.Name, &s.Phone, &s.Address, &s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *supplierRepository) FindByID(ctx context.Context, businessID, id string) (*model.Supplier, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	query := `
		SELECT id, business_id, name, phone, address, created_at, updated_at
		FROM suppliers
		WHERE id = $1 AND business_id = $2
	`
	var s model.Supplier
	err := r.pool.QueryRow(ctx, query, id, businessID).Scan(
		&s.ID, &s.BusinessID, &s.Name, &s.Phone, &s.Address, &s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, helper.ErrNotFound
		}
		return nil, err
	}
	return &s, nil
}

func (r *supplierRepository) FindAllByBusiness(ctx context.Context, businessID string) ([]model.Supplier, error) {
	return r.SearchByBusiness(ctx, businessID, "")
}

func (r *supplierRepository) SearchByBusiness(ctx context.Context, businessID, search string) ([]model.Supplier, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	query := `
		SELECT id, business_id, name, phone, address, created_at, updated_at
		FROM suppliers
		WHERE business_id = $1
	`
	args := []any{businessID}
	if search != "" {
		query += " AND (name ILIKE $2 OR COALESCE(phone, '') ILIKE $2 OR COALESCE(address, '') ILIKE $2)"
		args = append(args, "%"+search+"%")
	}
	query += " ORDER BY name ASC"

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []model.Supplier
	for rows.Next() {
		var s model.Supplier
		if err := rows.Scan(&s.ID, &s.BusinessID, &s.Name, &s.Phone, &s.Address, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, err
		}
		list = append(list, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return list, nil
}

func (r *supplierRepository) GetSummary(ctx context.Context, businessID, id string) (*model.SupplierSummary, error) {
	supplier, err := r.FindByID(ctx, businessID, id)
	if err != nil {
		return nil, err
	}

	summary := &model.SupplierSummary{
		Supplier:        *supplier,
		RecentPurchases: []model.StockPurchase{},
	}

	aggQuery := `
		SELECT COUNT(id), COALESCE(SUM(qty), 0), COALESCE(SUM(total_price), 0)
		FROM stock_purchases
		WHERE business_id = $1 AND supplier_id = $2
	`
	if err := r.pool.QueryRow(ctx, aggQuery, businessID, id).Scan(
		&summary.TotalOrders,
		&summary.TotalPurchasedQty,
		&summary.TotalPurchaseAmount,
	); err != nil {
		return nil, err
	}

	recentQuery := `
		SELECT sp.id, sp.business_id, sp.supplier_id, s.name, sp.product_id, p.name,
		       sp.qty, sp.purchase_price, sp.total_price, sp.note, sp.created_by, sp.created_at
		FROM stock_purchases sp
		JOIN suppliers s ON sp.supplier_id = s.id
		JOIN products p ON sp.product_id = p.id
		WHERE sp.business_id = $1 AND sp.supplier_id = $2
		ORDER BY sp.created_at DESC
		LIMIT 10
	`
	rows, err := r.pool.Query(ctx, recentQuery, businessID, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var sp model.StockPurchase
		if err := rows.Scan(
			&sp.ID, &sp.BusinessID, &sp.SupplierID, &sp.SupplierName, &sp.ProductID, &sp.ProductName,
			&sp.Qty, &sp.PurchasePrice, &sp.TotalPrice, &sp.Note, &sp.CreatedBy, &sp.CreatedAt,
		); err != nil {
			return nil, err
		}
		summary.RecentPurchases = append(summary.RecentPurchases, sp)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return summary, nil
}

func (r *supplierRepository) Update(ctx context.Context, businessID, id string, req model.UpdateSupplierRequest) (*model.Supplier, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	query := `
		UPDATE suppliers
		SET name = $1, phone = $2, address = $3, updated_at = NOW()
		WHERE id = $4 AND business_id = $5
		RETURNING id, business_id, name, phone, address, created_at, updated_at
	`
	var s model.Supplier
	err := r.pool.QueryRow(ctx, query, req.Name, req.Phone, req.Address, id, businessID).Scan(
		&s.ID, &s.BusinessID, &s.Name, &s.Phone, &s.Address, &s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, helper.ErrNotFound
		}
		return nil, err
	}
	return &s, nil
}

func (r *supplierRepository) Delete(ctx context.Context, businessID, id string) error {
	if r.pool == nil {
		return helper.ErrInternalServer
	}

	tag, err := r.pool.Exec(ctx, "DELETE FROM suppliers WHERE id = $1 AND business_id = $2", id, businessID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return helper.ErrNotFound
	}
	return nil
}
