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
	query := `
		SELECT id, business_id, name, phone, address, created_at, updated_at
		FROM suppliers
		WHERE business_id = $1
		ORDER BY name ASC
	`
	rows, err := r.pool.Query(ctx, query, businessID)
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
	return list, nil
}

func (r *supplierRepository) Update(ctx context.Context, businessID, id string, req model.UpdateSupplierRequest) (*model.Supplier, error) {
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
	tag, err := r.pool.Exec(ctx, "DELETE FROM suppliers WHERE id = $1 AND business_id = $2", id, businessID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return helper.ErrNotFound
	}
	return nil
}
