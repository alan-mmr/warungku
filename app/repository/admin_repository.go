package repository

import (
	"context"
	"fmt"

	"warungku/app/model"
	"warungku/helper"

	"github.com/jackc/pgx/v5/pgxpool"
)

type AdminRepository interface {
	GetOverview(ctx context.Context) (*model.AdminOverviewResponse, error)
	FindAllBusinesses(ctx context.Context, filter model.AdminBusinessFilter) ([]model.AdminBusinessItem, error)
	UpdateBusinessStatus(ctx context.Context, businessID string, isActive bool) error
	FindAllUsers(ctx context.Context, filter model.AdminUserFilter) ([]model.User, error)
	UpdateUserStatus(ctx context.Context, userID string, isActive bool) error
}

type adminRepository struct {
	pool *pgxpool.Pool
}

func NewAdminRepository(pool *pgxpool.Pool) AdminRepository {
	return &adminRepository{pool: pool}
}

func (r *adminRepository) GetOverview(ctx context.Context) (*model.AdminOverviewResponse, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	overview := &model.AdminOverviewResponse{}

	bizQuery := `
		SELECT
			COUNT(id),
			COUNT(id) FILTER (WHERE is_active = true),
			COUNT(id) FILTER (WHERE is_active = false)
		FROM businesses
	`
	if err := r.pool.QueryRow(ctx, bizQuery).Scan(
		&overview.TotalBusinesses,
		&overview.ActiveBusinesses,
		&overview.InactiveBusinesses,
	); err != nil {
		return nil, err
	}

	userQuery := `
		SELECT
			COUNT(id),
			COUNT(id) FILTER (WHERE role = 'owner'),
			COUNT(id) FILTER (WHERE role = 'cashier')
		FROM users
		WHERE role != 'admin'
	`
	if err := r.pool.QueryRow(ctx, userQuery).Scan(
		&overview.TotalUsers,
		&overview.TotalOwners,
		&overview.TotalCashiers,
	); err != nil {
		return nil, err
	}

	txQuery := `
		SELECT COUNT(id), COALESCE(SUM(total), 0)
		FROM transactions
		WHERE status != 'void'
	`
	if err := r.pool.QueryRow(ctx, txQuery).Scan(
		&overview.TotalTransactions,
		&overview.TotalGrossSales,
	); err != nil {
		return nil, err
	}

	return overview, nil
}

func (r *adminRepository) FindAllBusinesses(ctx context.Context, filter model.AdminBusinessFilter) ([]model.AdminBusinessItem, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	query := `
		SELECT
			b.id,
			b.owner_id,
			COALESCE(u.name, ''),
			COALESCE(u.email, ''),
			b.name,
			b.business_type,
			COALESCE(b.address, ''),
			COALESCE(b.phone, ''),
			b.is_active,
			b.created_at
		FROM businesses b
		LEFT JOIN users u ON b.owner_id = u.id
		WHERE 1=1
	`
	args := []any{}
	argIdx := 1

	if filter.Active != nil {
		query += fmt.Sprintf(" AND b.is_active = $%d", argIdx)
		args = append(args, *filter.Active)
		argIdx++
	}
	if filter.Search != "" {
		query += fmt.Sprintf(" AND (b.name ILIKE $%d OR b.business_type ILIKE $%d OR COALESCE(u.name, '') ILIKE $%d)", argIdx, argIdx, argIdx)
		args = append(args, "%"+filter.Search+"%")
		argIdx++
	}
	query += " ORDER BY b.created_at DESC LIMIT 200"

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []model.AdminBusinessItem
	for rows.Next() {
		var item model.AdminBusinessItem
		if err := rows.Scan(
			&item.ID, &item.OwnerID, &item.OwnerName, &item.OwnerEmail,
			&item.Name, &item.BusinessType, &item.Address, &item.Phone,
			&item.IsActive, &item.CreatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return list, nil
}

func (r *adminRepository) UpdateBusinessStatus(ctx context.Context, businessID string, isActive bool) error {
	if r.pool == nil {
		return helper.ErrInternalServer
	}

	tag, err := r.pool.Exec(ctx, "UPDATE businesses SET is_active = $1, updated_at = NOW() WHERE id = $2", isActive, businessID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return helper.ErrNotFound
	}
	return nil
}

func (r *adminRepository) FindAllUsers(ctx context.Context, filter model.AdminUserFilter) ([]model.User, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	query := `
		SELECT id, business_id, name, email, role, is_active, created_at, updated_at
		FROM users
		WHERE role != 'admin'
	`
	args := []any{}
	argIdx := 1

	if filter.Role != "" {
		query += fmt.Sprintf(" AND role = $%d", argIdx)
		args = append(args, filter.Role)
		argIdx++
	}
	if filter.Active != nil {
		query += fmt.Sprintf(" AND is_active = $%d", argIdx)
		args = append(args, *filter.Active)
		argIdx++
	}
	if filter.Search != "" {
		query += fmt.Sprintf(" AND (name ILIKE $%d OR email ILIKE $%d)", argIdx, argIdx)
		args = append(args, "%"+filter.Search+"%")
		argIdx++
	}
	query += " ORDER BY created_at DESC LIMIT 200"

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []model.User
	for rows.Next() {
		var u model.User
		if err := rows.Scan(&u.ID, &u.BusinessID, &u.Name, &u.Email, &u.Role, &u.IsActive, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, err
		}
		list = append(list, u)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return list, nil
}

func (r *adminRepository) UpdateUserStatus(ctx context.Context, userID string, isActive bool) error {
	if r.pool == nil {
		return helper.ErrInternalServer
	}

	tag, err := r.pool.Exec(ctx, "UPDATE users SET is_active = $1, updated_at = NOW() WHERE id = $2 AND role != 'admin'", isActive, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return helper.ErrNotFound
	}
	return nil
}
