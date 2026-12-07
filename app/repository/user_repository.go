package repository

import (
	"context"
	"errors"
	"time"

	"warungku/app/model"
	"warungku/helper"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type UserRepository interface {
	CreateUserWithBusiness(ctx context.Context, u *model.User, b *model.Business) error
	FindByEmail(ctx context.Context, email string) (*model.User, error)
	FindByID(ctx context.Context, id string) (*model.User, error)
	IsBusinessActive(ctx context.Context, businessID string) (bool, error)
	UpdateProfile(ctx context.Context, id, name, email string) (*model.User, error)
	UpdatePassword(ctx context.Context, id, passwordHash string) error
	CreateEmployee(ctx context.Context, u *model.User) error
	FindEmployeesByBusiness(ctx context.Context, businessID string) ([]model.User, error)
	FindEmployeeByID(ctx context.Context, businessID, id string) (*model.User, error)
	UpdateEmployee(ctx context.Context, businessID, id, name, email string) (*model.User, error)
	ResetEmployeePassword(ctx context.Context, businessID, id, passwordHash string) error
	UpdateEmployeeStatus(ctx context.Context, businessID, id string, isActive bool) error
}

type userRepository struct {
	pool *pgxpool.Pool
}

func NewUserRepository(pool *pgxpool.Pool) UserRepository {
	return &userRepository{pool: pool}
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func (r *userRepository) CreateUserWithBusiness(ctx context.Context, u *model.User, b *model.Business) error {
	if r.pool == nil {
		return helper.ErrInternalServer
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	now := time.Now()

	userQuery := `
		INSERT INTO users (name, email, password_hash, role, is_active, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, created_at, updated_at
	`
	err = tx.QueryRow(ctx, userQuery, u.Name, u.Email, u.PasswordHash, u.Role, true, now, now).
		Scan(&u.ID, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return helper.ErrConflict
		}
		return err
	}

	b.OwnerID = u.ID
	bizQuery := `
		INSERT INTO businesses (owner_id, name, business_type, address, phone, is_active, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, created_at, updated_at
	`
	err = tx.QueryRow(ctx, bizQuery, b.OwnerID, b.Name, b.BusinessType, b.Address, b.Phone, true, now, now).
		Scan(&b.ID, &b.CreatedAt, &b.UpdatedAt)
	if err != nil {
		return err
	}

	u.BusinessID = &b.ID
	updateUserQuery := `UPDATE users SET business_id = $1 WHERE id = $2`
	_, err = tx.Exec(ctx, updateUserQuery, b.ID, u.ID)
	if err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (r *userRepository) FindByEmail(ctx context.Context, email string) (*model.User, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	query := `
		SELECT id, business_id, name, email, password_hash, role, is_active, created_at, updated_at
		FROM users
		WHERE email = $1
	`
	row := r.pool.QueryRow(ctx, query, email)

	var u model.User
	err := row.Scan(&u.ID, &u.BusinessID, &u.Name, &u.Email, &u.PasswordHash, &u.Role, &u.IsActive, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, helper.ErrNotFound
		}
		return nil, err
	}

	return &u, nil
}

func (r *userRepository) FindByID(ctx context.Context, id string) (*model.User, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	query := `
		SELECT id, business_id, name, email, password_hash, role, is_active, created_at, updated_at
		FROM users
		WHERE id = $1
	`
	row := r.pool.QueryRow(ctx, query, id)

	var u model.User
	err := row.Scan(&u.ID, &u.BusinessID, &u.Name, &u.Email, &u.PasswordHash, &u.Role, &u.IsActive, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, helper.ErrNotFound
		}
		return nil, err
	}

	return &u, nil
}

func (r *userRepository) IsBusinessActive(ctx context.Context, businessID string) (bool, error) {
	if r.pool == nil {
		return false, helper.ErrInternalServer
	}

	var isActive bool
	err := r.pool.QueryRow(ctx, "SELECT is_active FROM businesses WHERE id = $1", businessID).Scan(&isActive)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return isActive, nil
}

func (r *userRepository) UpdateProfile(ctx context.Context, id, name, email string) (*model.User, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	query := `
		UPDATE users
		SET name = $1, email = $2, updated_at = NOW()
		WHERE id = $3
		RETURNING id, business_id, name, email, role, is_active, created_at, updated_at
	`
	var u model.User
	err := r.pool.QueryRow(ctx, query, name, email, id).
		Scan(&u.ID, &u.BusinessID, &u.Name, &u.Email, &u.Role, &u.IsActive, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, helper.ErrNotFound
		}
		if isUniqueViolation(err) {
			return nil, helper.ErrConflict
		}
		return nil, err
	}
	return &u, nil
}

func (r *userRepository) UpdatePassword(ctx context.Context, id, passwordHash string) error {
	if r.pool == nil {
		return helper.ErrInternalServer
	}

	query := `UPDATE users SET password_hash = $1, updated_at = NOW() WHERE id = $2`
	tag, err := r.pool.Exec(ctx, query, passwordHash, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return helper.ErrNotFound
	}
	return nil
}

func (r *userRepository) CreateEmployee(ctx context.Context, u *model.User) error {
	if r.pool == nil {
		return helper.ErrInternalServer
	}

	query := `
		INSERT INTO users (business_id, name, email, password_hash, role, is_active, created_at, updated_at)
		VALUES ($1, $2, $3, $4, 'cashier', true, NOW(), NOW())
		RETURNING id, role, is_active, created_at, updated_at
	`
	err := r.pool.QueryRow(ctx, query, u.BusinessID, u.Name, u.Email, u.PasswordHash).
		Scan(&u.ID, &u.Role, &u.IsActive, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return helper.ErrConflict
		}
		return err
	}
	return nil
}

func (r *userRepository) FindEmployeesByBusiness(ctx context.Context, businessID string) ([]model.User, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	query := `
		SELECT id, business_id, name, email, role, is_active, created_at, updated_at
		FROM users
		WHERE business_id = $1 AND role = 'cashier'
		ORDER BY created_at DESC
	`
	rows, err := r.pool.Query(ctx, query, businessID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var employees []model.User
	for rows.Next() {
		var u model.User
		if err := rows.Scan(&u.ID, &u.BusinessID, &u.Name, &u.Email, &u.Role, &u.IsActive, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, err
		}
		employees = append(employees, u)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return employees, nil
}

func (r *userRepository) FindEmployeeByID(ctx context.Context, businessID, id string) (*model.User, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	query := `
		SELECT id, business_id, name, email, role, is_active, created_at, updated_at
		FROM users
		WHERE business_id = $1 AND id = $2 AND role = 'cashier'
	`
	var u model.User
	err := r.pool.QueryRow(ctx, query, businessID, id).
		Scan(&u.ID, &u.BusinessID, &u.Name, &u.Email, &u.Role, &u.IsActive, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, helper.ErrNotFound
		}
		return nil, err
	}
	return &u, nil
}

func (r *userRepository) UpdateEmployee(ctx context.Context, businessID, id, name, email string) (*model.User, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	query := `
		UPDATE users
		SET name = $1, email = $2, updated_at = NOW()
		WHERE business_id = $3 AND id = $4 AND role = 'cashier'
		RETURNING id, business_id, name, email, role, is_active, created_at, updated_at
	`
	var u model.User
	err := r.pool.QueryRow(ctx, query, name, email, businessID, id).
		Scan(&u.ID, &u.BusinessID, &u.Name, &u.Email, &u.Role, &u.IsActive, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, helper.ErrNotFound
		}
		if isUniqueViolation(err) {
			return nil, helper.ErrConflict
		}
		return nil, err
	}
	return &u, nil
}

func (r *userRepository) ResetEmployeePassword(ctx context.Context, businessID, id, passwordHash string) error {
	if r.pool == nil {
		return helper.ErrInternalServer
	}

	query := `
		UPDATE users
		SET password_hash = $1, updated_at = NOW()
		WHERE business_id = $2 AND id = $3 AND role = 'cashier'
	`
	tag, err := r.pool.Exec(ctx, query, passwordHash, businessID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return helper.ErrNotFound
	}
	return nil
}

func (r *userRepository) UpdateEmployeeStatus(ctx context.Context, businessID, id string, isActive bool) error {
	if r.pool == nil {
		return helper.ErrInternalServer
	}

	query := `
		UPDATE users
		SET is_active = $1, updated_at = NOW()
		WHERE business_id = $2 AND id = $3 AND role = 'cashier'
	`
	tag, err := r.pool.Exec(ctx, query, isActive, businessID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return helper.ErrNotFound
	}
	return nil
}
