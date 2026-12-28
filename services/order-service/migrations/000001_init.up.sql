CREATE TABLE orders (
    id              UUID PRIMARY KEY,
    user_id         TEXT NOT NULL,
    flash_sale_id   UUID NOT NULL, -- tanpa FK: beda database
    status          TEXT NOT NULL CHECK (status IN ('PENDING_PAYMENT','PAID','CANCELLED')),
    total_amount    BIGINT NOT NULL CHECK (total_amount >= 0),
    idempotency_key TEXT NOT NULL,
    expires_at      TIMESTAMPTZ NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, idempotency_key)
);
CREATE UNIQUE INDEX uq_active_order_per_user ON orders (user_id, flash_sale_id) WHERE status <> 'CANCELLED';
CREATE INDEX idx_orders_expiry ON orders (expires_at) WHERE status = 'PENDING_PAYMENT';

CREATE TABLE order_items (
    id         BIGSERIAL PRIMARY KEY,
    order_id   UUID NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    product_id UUID NOT NULL, -- snapshot, tanpa FK
    quantity   INT NOT NULL CHECK (quantity > 0),
    unit_price BIGINT NOT NULL CHECK (unit_price >= 0),
    UNIQUE (order_id, product_id)
);

CREATE TABLE outbox (
    id           BIGSERIAL PRIMARY KEY,
    aggregate_id UUID NOT NULL,
    event_type   TEXT NOT NULL,
    payload      JSONB NOT NULL,
    published_at TIMESTAMPTZ
);
CREATE INDEX idx_outbox_pending ON outbox (id) WHERE published_at IS NULL;
