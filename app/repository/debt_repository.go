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

type DebtRepository interface {
	FindAll(ctx context.Context, businessID string, filter model.DebtFilter) ([]model.Debt, error)
	FindOverdue(ctx context.Context, businessID string) ([]model.Debt, error)
	GetSummary(ctx context.Context, businessID string, dueWithinDays int) (*model.DebtSummary, error)
	FindByID(ctx context.Context, businessID, id string) (*model.Debt, error)
	GetReminderData(ctx context.Context, businessID, id string) (string, *model.Debt, error)
	UpdateDueDate(ctx context.Context, businessID, id string, dueDate *string) (*model.Debt, error)
	PayDebt(ctx context.Context, businessID, debtID string, payment *model.DebtPayment) error
}

type debtRepository struct {
	pool *pgxpool.Pool
}

func NewDebtRepository(pool *pgxpool.Pool) DebtRepository {
	return &debtRepository{pool: pool}
}

func (r *debtRepository) FindAll(ctx context.Context, businessID string, filter model.DebtFilter) ([]model.Debt, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	query := `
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
		WHERE d.business_id = $1
	`
	args := []any{businessID}
	argIdx := 2

	if filter.Status != "" {
		query += fmt.Sprintf(" AND d.status = $%d", argIdx)
		args = append(args, filter.Status)
		argIdx++
	}
	if filter.CustomerID != "" {
		query += fmt.Sprintf(" AND d.customer_id = $%d", argIdx)
		args = append(args, filter.CustomerID)
		argIdx++
	}
	if filter.OverdueOnly {
		query += " AND d.status = 'open' AND d.due_date IS NOT NULL AND d.due_date < CURRENT_DATE"
	}
	if filter.DueBefore != "" {
		query += fmt.Sprintf(" AND d.due_date IS NOT NULL AND d.due_date <= $%d::date", argIdx)
		args = append(args, filter.DueBefore)
		argIdx++
	}
	if filter.DueAfter != "" {
		query += fmt.Sprintf(" AND d.due_date IS NOT NULL AND d.due_date >= $%d::date", argIdx)
		args = append(args, filter.DueAfter)
		argIdx++
	}

	if filter.OverdueOnly {
		query += " ORDER BY d.due_date ASC, d.created_at ASC"
	} else {
		query += " ORDER BY d.created_at DESC"
	}

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var debts []model.Debt
	for rows.Next() {
		var d model.Debt
		if err := rows.Scan(
			&d.ID, &d.BusinessID, &d.CustomerID, &d.CustomerName, &d.CustomerPhone,
			&d.TransactionID, &d.InvoiceNo, &d.Amount, &d.Remaining, &d.DueDate,
			&d.IsOverdue, &d.DaysOverdue, &d.Status, &d.CreatedAt,
		); err != nil {
			return nil, err
		}
		debts = append(debts, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return debts, nil
}

func (r *debtRepository) FindOverdue(ctx context.Context, businessID string) ([]model.Debt, error) {
	return r.FindAll(ctx, businessID, model.DebtFilter{OverdueOnly: true})
}

func (r *debtRepository) GetSummary(ctx context.Context, businessID string, dueWithinDays int) (*model.DebtSummary, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	if dueWithinDays <= 0 {
		dueWithinDays = 7
	}

	summary := &model.DebtSummary{
		DueWithinDays:    dueWithinDays,
		UpcomingDueDebts: []model.Debt{},
	}

	aggQuery := `
		SELECT
			COUNT(id),
			COALESCE(SUM(remaining), 0),
			COUNT(id) FILTER (WHERE due_date IS NOT NULL AND due_date < CURRENT_DATE),
			COALESCE(SUM(CASE WHEN due_date IS NOT NULL AND due_date < CURRENT_DATE THEN remaining ELSE 0 END), 0),
			COUNT(DISTINCT customer_id) FILTER (WHERE due_date IS NOT NULL AND due_date < CURRENT_DATE),
			COUNT(id) FILTER (WHERE due_date IS NOT NULL AND due_date >= CURRENT_DATE AND due_date <= CURRENT_DATE + $2::int),
			COALESCE(SUM(CASE WHEN due_date IS NOT NULL AND due_date >= CURRENT_DATE AND due_date <= CURRENT_DATE + $2::int THEN remaining ELSE 0 END), 0)
		FROM debts
		WHERE business_id = $1 AND status = 'open'
	`
	if err := r.pool.QueryRow(ctx, aggQuery, businessID, dueWithinDays).Scan(
		&summary.TotalOpenCount,
		&summary.TotalRemainingAmount,
		&summary.OverdueCount,
		&summary.TotalOverdueAmount,
		&summary.OverdueCustomersCount,
		&summary.UpcomingDueCount,
		&summary.TotalUpcomingDueAmount,
	); err != nil {
		return nil, err
	}

	upcomingQuery := `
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
			FALSE,
			0,
			d.status,
			d.created_at
		FROM debts d
		LEFT JOIN customers c ON d.customer_id = c.id
		LEFT JOIN transactions t ON d.transaction_id = t.id
		WHERE d.business_id = $1
		  AND d.status = 'open'
		  AND d.due_date IS NOT NULL
		  AND d.due_date >= CURRENT_DATE
		  AND d.due_date <= CURRENT_DATE + $2::int
		ORDER BY d.due_date ASC, d.created_at ASC
	`
	rows, err := r.pool.Query(ctx, upcomingQuery, businessID, dueWithinDays)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var d model.Debt
		if err := rows.Scan(
			&d.ID, &d.BusinessID, &d.CustomerID, &d.CustomerName, &d.CustomerPhone,
			&d.TransactionID, &d.InvoiceNo, &d.Amount, &d.Remaining, &d.DueDate,
			&d.IsOverdue, &d.DaysOverdue, &d.Status, &d.CreatedAt,
		); err != nil {
			return nil, err
		}
		summary.UpcomingDueDebts = append(summary.UpcomingDueDebts, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return summary, nil
}

func (r *debtRepository) FindByID(ctx context.Context, businessID, id string) (*model.Debt, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	query := `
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
		WHERE d.business_id = $1 AND d.id = $2
	`
	var d model.Debt
	err := r.pool.QueryRow(ctx, query, businessID, id).Scan(
		&d.ID, &d.BusinessID, &d.CustomerID, &d.CustomerName, &d.CustomerPhone,
		&d.TransactionID, &d.InvoiceNo, &d.Amount, &d.Remaining, &d.DueDate,
		&d.IsOverdue, &d.DaysOverdue, &d.Status, &d.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, helper.ErrNotFound
		}
		return nil, err
	}

	payQuery := `
		SELECT id, debt_id, amount, method, COALESCE(note, ''), received_by, paid_at
		FROM debt_payments
		WHERE debt_id = $1
		ORDER BY paid_at DESC
	`
	rows, err := r.pool.Query(ctx, payQuery, d.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var p model.DebtPayment
		if err := rows.Scan(&p.ID, &p.DebtID, &p.Amount, &p.Method, &p.Note, &p.ReceivedBy, &p.PaidAt); err != nil {
			return nil, err
		}
		d.Payments = append(d.Payments, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return &d, nil
}

func (r *debtRepository) GetReminderData(ctx context.Context, businessID, id string) (string, *model.Debt, error) {
	if r.pool == nil {
		return "", nil, helper.ErrInternalServer
	}

	debt, err := r.FindByID(ctx, businessID, id)
	if err != nil {
		return "", nil, err
	}

	var businessName string
	err = r.pool.QueryRow(ctx, "SELECT COALESCE(name, '') FROM businesses WHERE id = $1", businessID).Scan(&businessName)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", nil, err
	}

	return businessName, debt, nil
}

func (r *debtRepository) UpdateDueDate(ctx context.Context, businessID, id string, dueDate *string) (*model.Debt, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var status string
	err = tx.QueryRow(ctx, "SELECT status FROM debts WHERE id = $1 AND business_id = $2 FOR UPDATE", id, businessID).Scan(&status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, helper.ErrNotFound
		}
		return nil, err
	}

	if status != "open" {
		return nil, fmt.Errorf("%w: tanggal jatuh tempo hanya dapat diubah untuk utang yang masih terbuka", helper.ErrBadRequest)
	}

	var dDate any
	if dueDate != nil && *dueDate != "" {
		dDate = *dueDate
	}

	_, err = tx.Exec(ctx, "UPDATE debts SET due_date = $1 WHERE id = $2 AND business_id = $3", dDate, id, businessID)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return r.FindByID(ctx, businessID, id)
}

func (r *debtRepository) PayDebt(ctx context.Context, businessID, debtID string, payment *model.DebtPayment) error {
	if r.pool == nil {
		return helper.ErrInternalServer
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var remaining float64
	var status string
	var transactionID string
	err = tx.QueryRow(ctx, "SELECT remaining, status, transaction_id FROM debts WHERE id = $1 AND business_id = $2 FOR UPDATE", debtID, businessID).
		Scan(&remaining, &status, &transactionID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return helper.ErrNotFound
		}
		return err
	}

	if status == "paid" {
		return fmt.Errorf("%w: utang ini sudah lunas sepenuhnya", helper.ErrBadRequest)
	}
	if status == "cancelled" {
		return fmt.Errorf("%w: utang ini sudah dibatalkan", helper.ErrBadRequest)
	}

	payAmount := roundMoney(payment.Amount)
	if payAmount <= 0 {
		return fmt.Errorf("%w: nominal pembayaran harus lebih dari 0", helper.ErrBadRequest)
	}
	if payAmount > roundMoney(remaining)+0.001 {
		return fmt.Errorf("%w: nominal pembayaran (%v) melebihi sisa utang (%v)", helper.ErrBadRequest, payAmount, remaining)
	}
	if payAmount > remaining {
		payAmount = remaining
	}
	payment.Amount = payAmount

	payQuery := `
		INSERT INTO debt_payments (debt_id, amount, method, note, received_by, paid_at)
		VALUES ($1, $2, $3, $4, $5, NOW())
		RETURNING id, paid_at
	`
	err = tx.QueryRow(ctx, payQuery, debtID, payment.Amount, payment.Method, payment.Note, payment.ReceivedBy).
		Scan(&payment.ID, &payment.PaidAt)
	if err != nil {
		return err
	}
	payment.DebtID = debtID

	newRemaining := roundMoney(remaining - payment.Amount)
	newStatus := "open"
	if newRemaining <= 0.005 {
		newRemaining = 0
		newStatus = "paid"
	}

	updateDebtQuery := `UPDATE debts SET remaining = $1, status = $2 WHERE id = $3`
	_, err = tx.Exec(ctx, updateDebtQuery, newRemaining, newStatus, debtID)
	if err != nil {
		return err
	}

	var txTotal, txPaid float64
	var txStatus string
	err = tx.QueryRow(ctx, "SELECT total, paid_amount, status FROM transactions WHERE id = $1 AND business_id = $2 FOR UPDATE", transactionID, businessID).
		Scan(&txTotal, &txPaid, &txStatus)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if err == nil && txStatus != "void" {
		newTxPaid := roundMoney(txPaid + payment.Amount)
		newTxStatus := txStatus
		if newStatus == "paid" || newTxPaid >= txTotal {
			newTxStatus = "paid"
			if newTxPaid < txTotal {
				newTxPaid = txTotal
			}
		} else if newTxPaid > 0 {
			newTxStatus = "partial"
		}
		_, err = tx.Exec(ctx, "UPDATE transactions SET paid_amount = $1, status = $2 WHERE id = $3 AND business_id = $4", newTxPaid, newTxStatus, transactionID, businessID)
		if err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}
