-- ============================================================================
-- WARUNGKU INVENTORY PRO MIGRATION (Aditya Alif Santoso - 434241115)
-- Suppliers, Stock Purchases (stok masuk dari supplier), Stock Opnames
-- ============================================================================

-- 1. SUPPLIERS TABLE
CREATE TABLE IF NOT EXISTS suppliers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    name VARCHAR(120) NOT NULL,
    phone VARCHAR(30),
    address TEXT,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

-- 2. STOCK PURCHASES TABLE
CREATE TABLE IF NOT EXISTS stock_purchases (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    supplier_id UUID NOT NULL REFERENCES suppliers(id) ON DELETE RESTRICT,
    product_id UUID NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    qty NUMERIC(12, 2) NOT NULL,
    purchase_price NUMERIC(15, 2) NOT NULL,
    total_price NUMERIC(15, 2) NOT NULL,
    note TEXT,
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    CONSTRAINT chk_stock_purchase_qty CHECK (qty > 0),
    CONSTRAINT chk_stock_purchase_price CHECK (purchase_price >= 0)
);

-- 3. STOCK OPNAMES TABLE
CREATE TABLE IF NOT EXISTS stock_opnames (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    product_id UUID NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    system_stock NUMERIC(12, 2) NOT NULL,
    physical_stock NUMERIC(12, 2) NOT NULL,
    difference NUMERIC(12, 2) NOT NULL,
    reason VARCHAR(20) NOT NULL CHECK (reason IN ('damaged', 'expired', 'lost', 'other')),
    notes TEXT,
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

-- INDEXES FOR MULTI-TENANT QUERY OPTIMIZATION
CREATE INDEX IF NOT EXISTS idx_suppliers_business ON suppliers(business_id);
CREATE INDEX IF NOT EXISTS idx_stock_purchases_business ON stock_purchases(business_id, created_at);
CREATE INDEX IF NOT EXISTS idx_stock_purchases_supplier ON stock_purchases(supplier_id);
CREATE INDEX IF NOT EXISTS idx_stock_opnames_business ON stock_opnames(business_id, created_at);
CREATE INDEX IF NOT EXISTS idx_stock_opnames_product ON stock_opnames(product_id);
