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

type CustomerRepository interface {
	Create(ctx context.Context, c *model.Customer) error
	FindAll(ctx context.Context, businessID, search string) ([]model.Customer, error)
	FindByID(ctx context.Context, businessID, id string) (*model.Customer, error)
	Update(ctx context.Context, c *model.Customer) error
	Delete(ctx context.Context, businessID, id string) error
	GetSummary(ctx context.Context, businessID, id string) (*model.CustomerSummary, error)
}

type customerRepository struct {
	pool *pgxpool.Pool
}

func NewCustomerRepository(pool *pgxpool.Pool) CustomerRepository {
	return &customerRepository{pool: pool}
}

func (r *customerRepository) Create(ctx context.Context, c *model.Customer) error {
	if r.pool == nil {
		return helper.ErrInternalServer
	}

	query := `
		INSERT INTO customers (business_id, name, phone, note)
		VALUES ($1, $2, $3, $4)
		RETURNING id, created_at
	`
	return r.pool.QueryRow(ctx, query, c.BusinessID, c.Name, c.Phone, c.Note).
		Scan(&c.ID, &c.CreatedAt)
}

func (r *customerRepository) FindAll(ctx context.Context, businessID, search string) ([]model.Customer, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	query := `
		SELECT id, business_id, name, phone, note, created_at
		FROM customers
		WHERE business_id = $1
	`
	args := []any{businessID}
	if search != "" {
		query += " AND (name ILIKE $2 OR COALESCE(phone, '') ILIKE $2)"
		args = append(args, "%"+search+"%")
	}
	query += " ORDER BY created_at DESC"

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var customers []model.Customer
	for rows.Next() {
		var c model.Customer
		if err := rows.Scan(&c.ID, &c.BusinessID, &c.Name, &c.Phone, &c.Note, &c.CreatedAt); err != nil {
			return nil, err
		}
		customers = append(customers, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return customers, nil
}

func (r *customerRepository) FindByID(ctx context.Context, businessID, id string) (*model.Customer, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	query := `
		SELECT id, business_id, name, phone, note, created_at
		FROM customers
		WHERE business_id = $1 AND id = $2
	`
	var c model.Customer
	err := r.pool.QueryRow(ctx, query, businessID, id).
		Scan(&c.ID, &c.BusinessID, &c.Name, &c.Phone, &c.Note, &c.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, helper.ErrNotFound
		}
		return nil, err
	}

	return &c, nil
}

func (r *customerRepository) Update(ctx context.Context, c *model.Customer) error {
	if r.pool == nil {
		return helper.ErrInternalServer
	}

	query := `
		UPDATE customers
		SET name = $1, phone = $2, note = $3
		WHERE business_id = $4 AND id = $5
		RETURNING created_at
	`
	err := r.pool.QueryRow(ctx, query, c.Name, c.Phone, c.Note, c.BusinessID, c.ID).Scan(&c.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return helper.ErrNotFound
		}
		return err
	}
	return nil
}

func (r *customerRepository) Delete(ctx context.Context, businessID, id string) error {
	if r.pool == nil {
		return helper.ErrInternalServer
	}

	var hasOpenDebt bool
	if err := r.pool.QueryRow(
		ctx,
		"SELECT EXISTS(SELECT 1 FROM debts WHERE business_id = $1 AND customer_id = $2 AND status = 'open')",
		businessID, id,
	).Scan(&hasOpenDebt); err != nil {
		return err
	}
	if hasOpenDebt {
		return fmt.Errorf("%w: pelanggan tidak dapat dihapus karena masih memiliki piutang aktif", helper.ErrBadRequest)
	}

	tag, err := r.pool.Exec(ctx, "DELETE FROM customers WHERE business_id = $1 AND id = $2", businessID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return helper.ErrNotFound
	}
	return nil
}

func (r *customerRepository) GetSummary(ctx context.Context, businessID, id string) (*model.CustomerSummary, error) {
	customer, err := r.FindByID(ctx, businessID, id)
	if err != nil {
		return nil, err
	}

	summary := &model.CustomerSummary{
		Customer:           *customer,
		RecentTransactions: []model.Transaction{},
		ActiveDebts:        []model.Debt{},
	}

	txStatQuery := `
		SELECT COUNT(id), COALESCE(SUM(total), 0)
		FROM transactions
		WHERE business_id = $1 AND customer_id = $2 AND status != 'void'
	`
	if err := r.pool.QueryRow(ctx, txStatQuery, businessID, id).Scan(&summary.TotalTransactions, &summary.TotalSpent); err != nil {
		return nil, err
	}

	debtStatQuery := `
		SELECT
			COUNT(id),
			COALESCE(SUM(remaining), 0),
			COUNT(id) FILTER (WHERE due_date IS NOT NULL AND due_date < CURRENT_DATE),
			COALESCE(SUM(CASE WHEN due_date IS NOT NULL AND due_date < CURRENT_DATE THEN remaining ELSE 0 END), 0)
		FROM debts
		WHERE business_id = $1 AND customer_id = $2 AND status = 'open'
	`
	if err := r.pool.QueryRow(ctx, debtStatQuery, businessID, id).Scan(
		&summary.OpenDebtsCount,
		&summary.TotalRemainingDebt,
		&summary.OverdueDebtsCount,
		&summary.TotalOverdueDebt,
	); err != nil {
		return nil, err
	}

	recentTxQuery := `
		SELECT id, business_id, invoice_no, cashier_id, customer_id, subtotal, discount, total, paid_amount, payment_method, status, COALESCE(note, ''), created_at
		FROM transactions
		WHERE business_id = $1 AND customer_id = $2
		ORDER BY created_at DESC
		LIMIT 10
	`
	txRows, err := r.pool.Query(ctx, recentTxQuery, businessID, id)
	if err != nil {
		return nil, err
	}
	defer txRows.Close()

	for txRows.Next() {
		var t model.Transaction
		if err := txRows.Scan(
			&t.ID, &t.BusinessID, &t.InvoiceNo, &t.CashierID, &t.CustomerID,
			&t.Subtotal, &t.Discount, &t.Total, &t.PaidAmount, &t.PaymentMethod,
			&t.Status, &t.Note, &t.CreatedAt,
		); err != nil {
			return nil, err
		}
		if t.PaidAmount > t.Total {
			t.ChangeAmount = t.PaidAmount - t.Total
		}
		summary.RecentTransactions = append(summary.RecentTransactions, t)
	}
	if err := txRows.Err(); err != nil {
		return nil, err
	}

	activeDebtsQuery := `
		SELECT
			d.id,
			d.business_id,
			d.customer_id,
			COALESCE(c.name, ''),
			COALESCE(c.phone, ''),
			d.transaction_id,
			COALESCE(t.invoice_no, ''),
			d.amount,
			d.remaining,
			TO_CHAR(d.due_date, 'YYYY-MM-DD'),
			(d.status = 'open' AND d.due_date IS NOT NULL AND d.due_date < CURRENT_DATE),
			CASE
				WHEN d.status = 'open' AND d.due_date IS NOT NULL AND d.due_date < CURRENT_DATE
				THEN (CURRENT_DATE - d.due_date)::int
				ELSE 0
			END,
			d.status,
			d.created_at
		FROM debts d
		LEFT JOIN customers c ON d.customer_id = c.id
		LEFT JOIN transactions t ON d.transaction_id = t.id
		WHERE d.business_id = $1 AND d.customer_id = $2 AND d.status = 'open'
		ORDER BY d.due_date ASC NULLS LAST, d.created_at DESC
	`
	debtRows, err := r.pool.Query(ctx, activeDebtsQuery, businessID, id)
	if err != nil {
		return nil, err
	}
	defer debtRows.Close()

	for debtRows.Next() {
		var d model.Debt
		if err := debtRows.Scan(
			&d.ID, &d.BusinessID, &d.CustomerID, &d.CustomerName, &d.CustomerPhone,
			&d.TransactionID, &d.InvoiceNo, &d.Amount, &d.Remaining, &d.DueDate,
			&d.IsOverdue, &d.DaysOverdue, &d.Status, &d.CreatedAt,
		); err != nil {
			return nil, err
		}
		summary.ActiveDebts = append(summary.ActiveDebts, d)
	}
	if err := debtRows.Err(); err != nil {
		return nil, err
	}

	return summary, nil
}
