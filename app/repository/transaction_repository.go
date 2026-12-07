package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"warungku/app/model"
	"warungku/helper"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type TransactionRepository interface {
	CreateTransactionAtomic(ctx context.Context, t *model.Transaction, dueDate *string) error
	FindAll(ctx context.Context, businessID string, filter model.TransactionFilter) (*model.TransactionListResult, error)
	FindByID(ctx context.Context, businessID, id string) (*model.Transaction, error)
	GetReceipt(ctx context.Context, businessID, id string) (*model.TransactionReceipt, error)
	FindPaymentsByTransactionID(ctx context.Context, businessID, transactionID string) ([]model.TransactionPayment, error)
	VoidTransaction(ctx context.Context, businessID, id string, voidedBy string) error
}

type transactionRepository struct {
	pool *pgxpool.Pool
}

func NewTransactionRepository(pool *pgxpool.Pool) TransactionRepository {
	return &transactionRepository{pool: pool}
}

func (r *transactionRepository) CreateTransactionAtomic(ctx context.Context, t *model.Transaction, dueDate *string) error {
	if r.pool == nil {
		return helper.ErrInternalServer
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	now := time.Now()
	t.InvoiceNo = fmt.Sprintf("INV-%s-%06d", now.Format("20060102-150405"), now.Nanosecond()/1000)

	type pendingStockMovement struct {
		productID string
		qty       float64
	}
	var stockMovements []pendingStockMovement

	var subtotal float64
	for i := range t.Items {
		item := &t.Items[i]
		if item.ProductID == nil || *item.ProductID == "" {
			return fmt.Errorf("%w: product_id wajib diisi", helper.ErrBadRequest)
		}

		var pName string
		var pPrice, pCostPrice, pStock float64
		var trackStock bool
		prodQuery := `
			SELECT name, price, cost_price, stock, track_stock
			FROM products
			WHERE id = $1 AND business_id = $2 AND is_active = true
			FOR UPDATE
		`
		err := tx.QueryRow(ctx, prodQuery, *item.ProductID, t.BusinessID).
			Scan(&pName, &pPrice, &pCostPrice, &pStock, &trackStock)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%w: produk ID %s tidak ditemukan atau tidak aktif", helper.ErrNotFound, *item.ProductID)
			}
			return err
		}

		if item.VariantID != nil && *item.VariantID != "" {
			var vName string
			var vExtraPrice float64
			vQuery := `SELECT name, extra_price FROM product_variants WHERE id = $1 AND product_id = $2 AND is_active = true`
			err := tx.QueryRow(ctx, vQuery, *item.VariantID, *item.ProductID).Scan(&vName, &vExtraPrice)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return fmt.Errorf("%w: varian produk ID %s tidak ditemukan atau tidak aktif", helper.ErrNotFound, *item.VariantID)
				}
				return err
			}
			pPrice += vExtraPrice
			pName = fmt.Sprintf("%s (%s)", pName, vName)
		}

		if trackStock && pStock < item.Qty {
			return fmt.Errorf("%w: produk '%s' sisa %v, diminta %v", helper.ErrOutOfStock, pName, pStock, item.Qty)
		}

		item.ProductName = pName
		item.Price = pPrice
		item.CostPrice = pCostPrice
		item.Subtotal = pPrice * item.Qty
		subtotal += item.Subtotal

		if trackStock {
			stockDecrQuery := `UPDATE products SET stock = stock - $1, updated_at = NOW() WHERE id = $2 AND business_id = $3`
			_, err = tx.Exec(ctx, stockDecrQuery, item.Qty, *item.ProductID, t.BusinessID)
			if err != nil {
				return err
			}
			stockMovements = append(stockMovements, pendingStockMovement{
				productID: *item.ProductID,
				qty:       item.Qty,
			})
		}
	}

	t.Subtotal = subtotal
	t.Total = subtotal - t.Discount
	if t.Total < 0 {
		t.Total = 0
	}

	if t.PaidAmount > t.Total {
		t.ChangeAmount = t.PaidAmount - t.Total
	} else {
		t.ChangeAmount = 0
	}

	if t.PaidAmount >= t.Total {
		t.Status = "paid"
	} else if t.PaidAmount > 0 {
		t.Status = "partial"
	} else {
		t.Status = "debt"
	}

	if t.PaidAmount < t.Total && (t.CustomerID == nil || *t.CustomerID == "") {
		return fmt.Errorf("%w: pelanggan wajib dipilih jika pembayaran berstatus utang atau sebagian", helper.ErrBadRequest)
	}

	txInsertQuery := `
		INSERT INTO transactions (business_id, invoice_no, cashier_id, customer_id, subtotal, discount, total, paid_amount, payment_method, status, note, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, NOW())
		RETURNING id, created_at
	`
	err = tx.QueryRow(ctx, txInsertQuery,
		t.BusinessID, t.InvoiceNo, t.CashierID, t.CustomerID, t.Subtotal, t.Discount, t.Total, t.PaidAmount, t.PaymentMethod, t.Status, t.Note,
	).Scan(&t.ID, &t.CreatedAt)
	if err != nil {
		return err
	}

	for _, mv := range stockMovements {
		mvQuery := `
			INSERT INTO stock_movements (business_id, product_id, type, qty, note, ref_type, ref_id, created_by, created_at)
			VALUES ($1, $2, 'sale', -$3, $4, 'transaction', $5, $6, NOW())
		`
		note := fmt.Sprintf("Penjualan nota %s", t.InvoiceNo)
		_, err = tx.Exec(ctx, mvQuery, t.BusinessID, mv.productID, mv.qty, note, t.ID, t.CashierID)
		if err != nil {
			return err
		}
	}

	itemInsertQuery := `
		INSERT INTO transaction_items (transaction_id, product_id, variant_id, product_name, qty, price, cost_price, subtotal)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id
	`
	for i := range t.Items {
		item := &t.Items[i]
		item.TransactionID = t.ID
		err = tx.QueryRow(ctx, itemInsertQuery,
			t.ID, item.ProductID, item.VariantID, item.ProductName, item.Qty, item.Price, item.CostPrice, item.Subtotal,
		).Scan(&item.ID)
		if err != nil {
			return err
		}
	}

	if len(t.Payments) > 0 {
		paymentInsertQuery := `
			INSERT INTO transaction_payments (transaction_id, method, amount, reference_no, note, paid_at)
			VALUES ($1, $2, $3, NULLIF($4, ''), NULLIF($5, ''), NOW())
			RETURNING id, paid_at
		`
		for i := range t.Payments {
			p := &t.Payments[i]
			p.TransactionID = t.ID
			err = tx.QueryRow(ctx, paymentInsertQuery,
				t.ID, p.Method, p.Amount, p.ReferenceNo, p.Note,
			).Scan(&p.ID, &p.PaidAt)
			if err != nil {
				return err
			}
		}
	}

	if t.PaidAmount < t.Total {
		remaining := t.Total - t.PaidAmount
		debtQuery := `
			INSERT INTO debts (business_id, customer_id, transaction_id, amount, remaining, due_date, status, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, 'open', NOW())
		`
		var dDate any
		if dueDate != nil && *dueDate != "" {
			dDate = *dueDate
		}
		_, err = tx.Exec(ctx, debtQuery, t.BusinessID, *t.CustomerID, t.ID, t.Total, remaining, dDate)
		if err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

func (r *transactionRepository) FindAll(ctx context.Context, businessID string, filter model.TransactionFilter) (*model.TransactionListResult, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	page := filter.Page
	if page <= 0 {
		page = 1
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}

	whereClause := " WHERE business_id = $1"
	args := []any{businessID}
	argIdx := 2

	if filter.Status != "" {
		whereClause += fmt.Sprintf(" AND status = $%d", argIdx)
		args = append(args, filter.Status)
		argIdx++
	}
	if filter.Date != "" {
		whereClause += fmt.Sprintf(" AND DATE(created_at) = $%d::date", argIdx)
		args = append(args, filter.Date)
		argIdx++
	}
	if filter.StartDate != "" {
		whereClause += fmt.Sprintf(" AND DATE(created_at) >= $%d::date", argIdx)
		args = append(args, filter.StartDate)
		argIdx++
	}
	if filter.EndDate != "" {
		whereClause += fmt.Sprintf(" AND DATE(created_at) <= $%d::date", argIdx)
		args = append(args, filter.EndDate)
		argIdx++
	}
	if filter.PaymentMethod != "" {
		whereClause += fmt.Sprintf(" AND payment_method = $%d", argIdx)
		args = append(args, filter.PaymentMethod)
		argIdx++
	}
	if filter.Search != "" {
		whereClause += fmt.Sprintf(" AND (invoice_no ILIKE $%d OR COALESCE(note, '') ILIKE $%d)", argIdx, argIdx)
		args = append(args, "%"+filter.Search+"%")
		argIdx++
	}
	if filter.CustomerID != "" {
		whereClause += fmt.Sprintf(" AND customer_id = $%d", argIdx)
		args = append(args, filter.CustomerID)
		argIdx++
	}
	if filter.CashierID != "" {
		whereClause += fmt.Sprintf(" AND cashier_id = $%d", argIdx)
		args = append(args, filter.CashierID)
		argIdx++
	}

	var totalCount int
	countQuery := "SELECT COUNT(id) FROM transactions" + whereClause
	if err := r.pool.QueryRow(ctx, countQuery, args...).Scan(&totalCount); err != nil {
		return nil, err
	}

	offset := (page - 1) * limit
	dataQuery := `
		SELECT id, business_id, invoice_no, cashier_id, customer_id, subtotal, discount, total, paid_amount, payment_method, status, COALESCE(note, ''), created_at
		FROM transactions` + whereClause + fmt.Sprintf(" ORDER BY created_at DESC, id DESC LIMIT $%d OFFSET $%d", argIdx, argIdx+1)
	dataArgs := append(append([]any{}, args...), limit, offset)

	rows, err := r.pool.Query(ctx, dataQuery, dataArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var transactions []model.Transaction
	var txIDs []string
	for rows.Next() {
		var t model.Transaction
		if err := rows.Scan(
			&t.ID, &t.BusinessID, &t.InvoiceNo, &t.CashierID, &t.CustomerID,
			&t.Subtotal, &t.Discount, &t.Total, &t.PaidAmount, &t.PaymentMethod,
			&t.Status, &t.Note, &t.CreatedAt,
		); err != nil {
			return nil, err
		}
		if t.PaidAmount > t.Total {
			t.ChangeAmount = t.PaidAmount - t.Total
		}
		transactions = append(transactions, t)
		txIDs = append(txIDs, t.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(txIDs) > 0 {
		paymentsByTx, err := r.fetchPaymentsByTransactionIDs(ctx, txIDs)
		if err != nil {
			return nil, err
		}
		for i := range transactions {
			if p, ok := paymentsByTx[transactions[i].ID]; ok {
				transactions[i].Payments = p
			}
		}
	}

	if transactions == nil {
		transactions = []model.Transaction{}
	}

	return &model.TransactionListResult{
		Transactions: transactions,
		TotalCount:   totalCount,
		Page:         page,
		Limit:        limit,
	}, nil
}

func (r *transactionRepository) FindByID(ctx context.Context, businessID, id string) (*model.Transaction, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	query := `
		SELECT id, business_id, invoice_no, cashier_id, customer_id, subtotal, discount, total, paid_amount, payment_method, status, COALESCE(note, ''), created_at
		FROM transactions
		WHERE business_id = $1 AND id = $2
	`
	var t model.Transaction
	err := r.pool.QueryRow(ctx, query, businessID, id).Scan(
		&t.ID, &t.BusinessID, &t.InvoiceNo, &t.CashierID, &t.CustomerID,
		&t.Subtotal, &t.Discount, &t.Total, &t.PaidAmount, &t.PaymentMethod,
		&t.Status, &t.Note, &t.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, helper.ErrNotFound
		}
		return nil, err
	}

	if t.PaidAmount > t.Total {
		t.ChangeAmount = t.PaidAmount - t.Total
	}

	items, err := r.fetchItemsForTransaction(ctx, t.ID)
	if err != nil {
		return nil, err
	}
	t.Items = items

	payments, err := r.fetchPaymentsForTransaction(ctx, t.ID)
	if err != nil {
		return nil, err
	}
	t.Payments = payments

	return &t, nil
}

func (r *transactionRepository) GetReceipt(ctx context.Context, businessID, id string) (*model.TransactionReceipt, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	query := `
		SELECT
			COALESCE(b.name, ''),
			COALESCE(b.address, ''),
			COALESCE(b.phone, ''),
			t.id,
			t.invoice_no,
			t.created_at,
			COALESCE(u.name, ''),
			COALESCE(c.name, ''),
			COALESCE(c.phone, ''),
			t.subtotal,
			t.discount,
			t.total,
			t.paid_amount,
			t.payment_method,
			t.status,
			COALESCE(t.note, '')
		FROM transactions t
		JOIN businesses b ON t.business_id = b.id
		LEFT JOIN users u ON t.cashier_id = u.id
		LEFT JOIN customers c ON t.customer_id = c.id
		WHERE t.business_id = $1 AND t.id = $2
	`
	var receipt model.TransactionReceipt
	err := r.pool.QueryRow(ctx, query, businessID, id).Scan(
		&receipt.BusinessName,
		&receipt.BusinessAddress,
		&receipt.BusinessPhone,
		&receipt.TransactionID,
		&receipt.InvoiceNo,
		&receipt.CreatedAt,
		&receipt.CashierName,
		&receipt.CustomerName,
		&receipt.CustomerPhone,
		&receipt.Subtotal,
		&receipt.Discount,
		&receipt.Total,
		&receipt.PaidAmount,
		&receipt.PaymentMethod,
		&receipt.Status,
		&receipt.Note,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, helper.ErrNotFound
		}
		return nil, err
	}

	if receipt.PaidAmount > receipt.Total {
		receipt.ChangeAmount = receipt.PaidAmount - receipt.Total
	}

	items, err := r.fetchItemsForTransaction(ctx, receipt.TransactionID)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []model.TransactionItem{}
	}
	receipt.Items = items

	payments, err := r.fetchPaymentsForTransaction(ctx, receipt.TransactionID)
	if err != nil {
		return nil, err
	}
	if payments == nil {
		payments = []model.TransactionPayment{}
	}
	receipt.Payments = payments

	debtQuery := `
		SELECT
			id,
			remaining,
			TO_CHAR(due_date, 'YYYY-MM-DD'),
			status,
			(status = 'open' AND due_date IS NOT NULL AND due_date < CURRENT_DATE),
			CASE
				WHEN status = 'open' AND due_date IS NOT NULL AND due_date < CURRENT_DATE
				THEN (CURRENT_DATE - due_date)::int
				ELSE 0
			END
		FROM debts
		WHERE transaction_id = $1 AND business_id = $2
		LIMIT 1
	`
	var debtInfo model.ReceiptDebtInfo
	err = r.pool.QueryRow(ctx, debtQuery, receipt.TransactionID, businessID).Scan(
		&debtInfo.DebtID,
		&debtInfo.Remaining,
		&debtInfo.DueDate,
		&debtInfo.Status,
		&debtInfo.IsOverdue,
		&debtInfo.DaysOverdue,
	)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if err == nil {
		receipt.Debt = &debtInfo
	}

	return &receipt, nil
}

func (r *transactionRepository) FindPaymentsByTransactionID(ctx context.Context, businessID, transactionID string) ([]model.TransactionPayment, error) {
	if r.pool == nil {
		return nil, helper.ErrInternalServer
	}

	var exists string
	err := r.pool.QueryRow(ctx, "SELECT id FROM transactions WHERE id = $1 AND business_id = $2", transactionID, businessID).Scan(&exists)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, helper.ErrNotFound
		}
		return nil, err
	}

	return r.fetchPaymentsForTransaction(ctx, transactionID)
}

func (r *transactionRepository) fetchItemsForTransaction(ctx context.Context, transactionID string) ([]model.TransactionItem, error) {
	itemQuery := `
		SELECT id, transaction_id, product_id, variant_id, product_name, qty, price, cost_price, subtotal
		FROM transaction_items
		WHERE transaction_id = $1
		ORDER BY id ASC
	`
	rows, err := r.pool.Query(ctx, itemQuery, transactionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []model.TransactionItem
	for rows.Next() {
		var item model.TransactionItem
		if err := rows.Scan(
			&item.ID, &item.TransactionID, &item.ProductID, &item.VariantID,
			&item.ProductName, &item.Qty, &item.Price, &item.CostPrice, &item.Subtotal,
		); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return items, nil
}

func (r *transactionRepository) fetchPaymentsForTransaction(ctx context.Context, transactionID string) ([]model.TransactionPayment, error) {
	query := `
		SELECT id, transaction_id, method, amount, COALESCE(reference_no, ''), COALESCE(note, ''), paid_at
		FROM transaction_payments
		WHERE transaction_id = $1
		ORDER BY paid_at ASC, id ASC
	`
	rows, err := r.pool.Query(ctx, query, transactionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var payments []model.TransactionPayment
	for rows.Next() {
		var p model.TransactionPayment
		if err := rows.Scan(&p.ID, &p.TransactionID, &p.Method, &p.Amount, &p.ReferenceNo, &p.Note, &p.PaidAt); err != nil {
			return nil, err
		}
		payments = append(payments, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return payments, nil
}

func (r *transactionRepository) fetchPaymentsByTransactionIDs(ctx context.Context, transactionIDs []string) (map[string][]model.TransactionPayment, error) {
	query := `
		SELECT id, transaction_id, method, amount, COALESCE(reference_no, ''), COALESCE(note, ''), paid_at
		FROM transaction_payments
		WHERE transaction_id = ANY($1::uuid[])
		ORDER BY paid_at ASC, id ASC
	`
	rows, err := r.pool.Query(ctx, query, transactionIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[string][]model.TransactionPayment)
	for rows.Next() {
		var p model.TransactionPayment
		if err := rows.Scan(&p.ID, &p.TransactionID, &p.Method, &p.Amount, &p.ReferenceNo, &p.Note, &p.PaidAt); err != nil {
			return nil, err
		}
		result[p.TransactionID] = append(result[p.TransactionID], p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return result, nil
}

func (r *transactionRepository) VoidTransaction(ctx context.Context, businessID, id string, voidedBy string) error {
	if r.pool == nil {
		return helper.ErrInternalServer
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var status, invoiceNo string
	err = tx.QueryRow(ctx, "SELECT status, invoice_no FROM transactions WHERE id = $1 AND business_id = $2 FOR UPDATE", id, businessID).
		Scan(&status, &invoiceNo)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return helper.ErrNotFound
		}
		return err
	}

	if status == "void" {
		return fmt.Errorf("%w: transaksi sudah dibatalkan sebelumnya", helper.ErrBadRequest)
	}

	itemQuery := `SELECT product_id, qty FROM transaction_items WHERE transaction_id = $1`
	rows, err := tx.Query(ctx, itemQuery, id)
	if err != nil {
		return err
	}
	defer rows.Close()

	type returnItem struct {
		prodID *string
		qty    float64
	}
	var toReturn []returnItem
	for rows.Next() {
		var ri returnItem
		if err := rows.Scan(&ri.prodID, &ri.qty); err != nil {
			return err
		}
		toReturn = append(toReturn, ri)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()

	for _, item := range toReturn {
		if item.prodID != nil {
			_, err = tx.Exec(ctx, "UPDATE products SET stock = stock + $1, updated_at = NOW() WHERE id = $2 AND business_id = $3", item.qty, *item.prodID, businessID)
			if err != nil {
				return err
			}

			mvQuery := `
				INSERT INTO stock_movements (business_id, product_id, type, qty, note, ref_type, ref_id, created_by, created_at)
				VALUES ($1, $2, 'void_return', $3, $4, 'transaction', $5, $6, NOW())
			`
			note := fmt.Sprintf("Pengembalian stok pembatalan nota %s", invoiceNo)
			_, err = tx.Exec(ctx, mvQuery, businessID, *item.prodID, item.qty, note, id, voidedBy)
			if err != nil {
				return err
			}
		}
	}

	_, err = tx.Exec(ctx, "UPDATE transactions SET status = 'void' WHERE id = $1 AND business_id = $2", id, businessID)
	if err != nil {
		return err
	}

	_, err = tx.Exec(ctx, "UPDATE debts SET status = 'cancelled' WHERE transaction_id = $1 AND business_id = $2", id, businessID)
	if err != nil {
		return err
	}

	return tx.Commit(ctx)
}
