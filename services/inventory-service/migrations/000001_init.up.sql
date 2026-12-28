CREATE TABLE products (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    sku        TEXT NOT NULL UNIQUE,
    name       TEXT NOT NULL,
    price      BIGINT NOT NULL CHECK (price >= 0), -- rupiah
    stock      INT NOT NULL CHECK (stock >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE flash_sales (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    product_id  UUID NOT NULL REFERENCES products(id),
    sale_price  BIGINT NOT NULL CHECK (sale_price >= 0),
    total_stock INT NOT NULL CHECK (total_stock > 0),
    sold_count  INT NOT NULL DEFAULT 0,
    starts_at   TIMESTAMPTZ NOT NULL,
    ends_at     TIMESTAMPTZ NOT NULL,
    CHECK (ends_at > starts_at),
    -- jaring pengaman terakhir terhadap overselling
    CHECK (sold_count BETWEEN 0 AND total_stock)
);

-- dedup event: satu order hanya dihitung/dilepas sekali
CREATE TABLE stock_ledger (
    order_id      UUID PRIMARY KEY,
    flash_sale_id UUID NOT NULL REFERENCES flash_sales(id),
    quantity      INT NOT NULL CHECK (quantity > 0),
    state         TEXT NOT NULL CHECK (state IN ('RESERVED','RELEASED')),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
