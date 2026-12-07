DO $$
DECLARE
    con RECORD;
BEGIN
    FOR con IN
        SELECT conname
        FROM pg_constraint
        WHERE conrelid = 'transactions'::regclass
          AND contype = 'c'
          AND pg_get_constraintdef(oid) ILIKE '%payment_method%'
    LOOP
        EXECUTE format('ALTER TABLE transactions DROP CONSTRAINT %I', con.conname);
    END LOOP;

    ALTER TABLE transactions
        ADD CONSTRAINT chk_transactions_payment_method
        CHECK (payment_method IN ('cash', 'qris', 'transfer', 'debt', 'split'));
END $$;

CREATE TABLE IF NOT EXISTS transaction_payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    transaction_id UUID NOT NULL REFERENCES transactions(id) ON DELETE CASCADE,
    method VARCHAR(20) NOT NULL CHECK (method IN ('cash', 'qris', 'transfer')),
    amount NUMERIC(15, 2) NOT NULL CHECK (amount > 0),
    reference_no VARCHAR(100),
    note TEXT,
    paid_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_transaction_payments_tx ON transaction_payments(transaction_id);
CREATE INDEX IF NOT EXISTS idx_transaction_payments_paid_at ON transaction_payments(paid_at);

ALTER TABLE debts ADD COLUMN IF NOT EXISTS due_date DATE;

CREATE INDEX IF NOT EXISTS idx_debts_business_due_date ON debts(business_id, status, due_date);
CREATE INDEX IF NOT EXISTS idx_debt_payments_paid_at ON debt_payments(paid_at);
CREATE INDEX IF NOT EXISTS idx_customers_business_name ON customers(business_id, name);

CREATE TABLE IF NOT EXISTS cashier_shifts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    cashier_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    opening_cash NUMERIC(15, 2) NOT NULL DEFAULT 0.00 CHECK (opening_cash >= 0),
    expected_cash NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    actual_cash NUMERIC(15, 2),
    cash_difference NUMERIC(15, 2),
    status VARCHAR(20) NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'closed')),
    note TEXT,
    opened_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    closed_at TIMESTAMP WITH TIME ZONE
);

CREATE INDEX IF NOT EXISTS idx_cashier_shifts_business_status ON cashier_shifts(business_id, status, opened_at DESC);
CREATE INDEX IF NOT EXISTS idx_cashier_shifts_cashier_status ON cashier_shifts(cashier_id, status);
CREATE UNIQUE INDEX IF NOT EXISTS uq_cashier_shifts_one_open ON cashier_shifts(business_id, cashier_id) WHERE status = 'open';
