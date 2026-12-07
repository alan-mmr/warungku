package repository

import (
	"context"
	"errors"

	"warungku/app/model"
	"warungku/helper"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type BusinessRepository interface {
	FindByID(ctx context.Context, id string) (*model.Business, error)
	Update(ctx context.Context, b *model.Business) error
}

type businessRepository struct {
	pool *pgxpool.Pool
}

func NewBusinessRepository(pool *pgxpool.Pool) BusinessRepository {
	return &businessRepository{pool: pool}
}

func (r *businessRepository) FindByID(ctx context.Context, id string) (*model.Business, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	query := `
		SELECT id, owner_id, name, business_type, COALESCE(address, ''), COALESCE(phone, ''), is_active, created_at, updated_at
		FROM businesses
		WHERE id = $1 AND is_active = true
	`
	var b model.Business
	err := r.pool.QueryRow(ctx, query, id).
		Scan(&b.ID, &b.OwnerID, &b.Name, &b.BusinessType, &b.Address, &b.Phone, &b.IsActive, &b.CreatedAt, &b.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, helper.ErrNotFound
		}
		return nil, err
	}

	return &b, nil
}

func (r *businessRepository) Update(ctx context.Context, b *model.Business) error {
	if r.pool == nil {
		return helper.ErrInternalServer
	}

	query := `
		UPDATE businesses
		SET name = $1, business_type = $2, address = $3, phone = $4, updated_at = NOW()
		WHERE id = $5 AND is_active = true
		RETURNING owner_id, is_active, created_at, updated_at
	`
	err := r.pool.QueryRow(ctx, query, b.Name, b.BusinessType, b.Address, b.Phone, b.ID).
		Scan(&b.OwnerID, &b.IsActive, &b.CreatedAt, &b.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return helper.ErrNotFound
		}
		return err
	}

	return nil
}
