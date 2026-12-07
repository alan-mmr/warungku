package repository

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"warungku/app/model"
	"warungku/helper"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ExpenseRepository interface {
	Create(ctx context.Context, e *model.Expense) error
	FindAll(ctx context.Context, businessID string, filter model.ExpenseFilter) ([]model.Expense, error)
	FindByID(ctx context.Context, businessID, id string) (*model.Expense, error)
	Update(ctx context.Context, e *model.Expense) error
	Delete(ctx context.Context, businessID, id string) error
	GetSummary(ctx context.Context, businessID, startDate, endDate string) (*model.ExpenseSummaryResponse, error)
}

type expenseRepository struct {
	pool *pgxpool.Pool
}

func NewExpenseRepository(pool *pgxpool.Pool) ExpenseRepository {
	return &expenseRepository{pool: pool}
}

func (r *expenseRepository) Create(ctx context.Context, e *model.Expense) error {
	if r.pool == nil {
		return helper.ErrInternalServer
	}

	query := `
		INSERT INTO expenses (business_id, category, amount, note, spent_at, created_by, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, NOW())
		RETURNING id, created_at
	`
	if e.SpentAt.IsZero() {
		e.SpentAt = time.Now()
	}
	return r.pool.QueryRow(ctx, query, e.BusinessID, e.Category, e.Amount, e.Note, e.SpentAt, e.CreatedBy).
		Scan(&e.ID, &e.CreatedAt)
}

func (r *expenseRepository) FindAll(ctx context.Context, businessID string, filter model.ExpenseFilter) ([]model.Expense, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	query := `
		SELECT id, business_id, category, amount, COALESCE(note, ''), spent_at, created_by, created_at
		FROM expenses
		WHERE business_id = $1
	`
	args := []any{businessID}
	argIdx := 2

	if filter.Category != "" {
		query += fmt.Sprintf(" AND category = $%d", argIdx)
		args = append(args, filter.Category)
		argIdx++
	}
	if filter.Date != "" {
		query += fmt.Sprintf(" AND DATE(spent_at) = $%d::date", argIdx)
		args = append(args, filter.Date)
		argIdx++
	}
	if filter.Month != "" {
		query += fmt.Sprintf(" AND TO_CHAR(spent_at, 'YYYY-MM') = $%d", argIdx)
		args = append(args, filter.Month)
		argIdx++
	}
	if filter.StartDate != "" {
		query += fmt.Sprintf(" AND DATE(spent_at) >= $%d::date", argIdx)
		args = append(args, filter.StartDate)
		argIdx++
	}
	if filter.EndDate != "" {
		query += fmt.Sprintf(" AND DATE(spent_at) <= $%d::date", argIdx)
		args = append(args, filter.EndDate)
		argIdx++
	}

	query += " ORDER BY spent_at DESC, created_at DESC"

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var expenses []model.Expense
	for rows.Next() {
		var e model.Expense
		if err := rows.Scan(&e.ID, &e.BusinessID, &e.Category, &e.Amount, &e.Note, &e.SpentAt, &e.CreatedBy, &e.CreatedAt); err != nil {
			return nil, err
		}
		expenses = append(expenses, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return expenses, nil
}

func (r *expenseRepository) FindByID(ctx context.Context, businessID, id string) (*model.Expense, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	query := `
		SELECT id, business_id, category, amount, COALESCE(note, ''), spent_at, created_by, created_at
		FROM expenses
		WHERE business_id = $1 AND id = $2
	`
	var e model.Expense
	err := r.pool.QueryRow(ctx, query, businessID, id).
		Scan(&e.ID, &e.BusinessID, &e.Category, &e.Amount, &e.Note, &e.SpentAt, &e.CreatedBy, &e.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, helper.ErrNotFound
		}
		return nil, err
	}

	return &e, nil
}

func (r *expenseRepository) Update(ctx context.Context, e *model.Expense) error {
	if r.pool == nil {
		return helper.ErrInternalServer
	}

	query := `
		UPDATE expenses
		SET category = $1, amount = $2, note = $3, spent_at = $4
		WHERE business_id = $5 AND id = $6
		RETURNING created_by, created_at
	`
	err := r.pool.QueryRow(ctx, query, e.Category, e.Amount, e.Note, e.SpentAt, e.BusinessID, e.ID).
		Scan(&e.CreatedBy, &e.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return helper.ErrNotFound
		}
		return err
	}
	return nil
}

func (r *expenseRepository) Delete(ctx context.Context, businessID, id string) error {
	if r.pool == nil {
		return helper.ErrInternalServer
	}

	query := `DELETE FROM expenses WHERE business_id = $1 AND id = $2`
	tag, err := r.pool.Exec(ctx, query, businessID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return helper.ErrNotFound
	}
	return nil
}

func (r *expenseRepository) GetSummary(ctx context.Context, businessID, startDate, endDate string) (*model.ExpenseSummaryResponse, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	query := `
		SELECT category, COALESCE(SUM(amount), 0), COUNT(id)
		FROM expenses
		WHERE business_id = $1
		  AND DATE(spent_at) >= $2::date
		  AND DATE(spent_at) <= $3::date
		GROUP BY category
		ORDER BY SUM(amount) DESC, category ASC
	`
	rows, err := r.pool.Query(ctx, query, businessID, startDate, endDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []model.ExpenseCategorySummaryItem
	var totalAmount float64
	var totalCount int
	for rows.Next() {
		var item model.ExpenseCategorySummaryItem
		if err := rows.Scan(&item.Category, &item.TotalAmount, &item.Count); err != nil {
			return nil, err
		}
		totalAmount += item.TotalAmount
		totalCount += item.Count
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range items {
		if totalAmount > 0 {
			items[i].Percentage = math.Round(((items[i].TotalAmount/totalAmount)*100)*100) / 100
		}
	}
	if items == nil {
		items = []model.ExpenseCategorySummaryItem{}
	}

	return &model.ExpenseSummaryResponse{
		StartDate:   startDate,
		EndDate:     endDate,
		TotalCount:  totalCount,
		TotalAmount: roundMoney(totalAmount),
		ByCategory:  items,
	}, nil
}
