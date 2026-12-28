package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"flashsale/services/order-service/internal/domain"
)

type OrderRepo struct{ DB *pgxpool.Pool }

func (r OrderRepo) Save(ctx context.Context, o domain.Order) error {
	err := pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		// idempotency_key = order_id, karena order_id sudah diturunkan dari key klien.
		tag, err := tx.Exec(ctx, `
			INSERT INTO orders (id, user_id, flash_sale_id, status, total_amount, idempotency_key, expires_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT (id) DO NOTHING`,
			o.ID, o.UserID, o.FlashSaleID, string(domain.PendingPayment), o.UnitPrice*int64(o.Quantity), o.ID, o.ExpiresAt)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO order_items (order_id, product_id, quantity, unit_price) VALUES ($1, $2, $3, $4)`,
			o.ID, o.ProductID, o.Quantity, o.UnitPrice)
		return err
	})
	// Kelas 22 (data tidak valid) dan 23 (pelanggaran constraint) percuma diulang.
	var pg *pgconn.PgError
	if errors.As(err, &pg) && (pg.Code[:2] == "22" || pg.Code[:2] == "23") {
		return fmt.Errorf("%w: %s", domain.ErrPermanent, pg.Message)
	}
	return err
}

func (r OrderRepo) Pay(ctx context.Context, id, userID string) (bool, error) {
	tag, err := r.DB.Exec(ctx, `UPDATE orders SET status = 'PAID', updated_at = now()
		WHERE id::text = $1 AND user_id = $2 AND status = 'PENDING_PAYMENT' AND expires_at > now()`, id, userID)
	return tag.RowsAffected() == 1, err
}

// Satu statement: perubahan status dan outbox berhasil atau gagal bersama.
const cancelSQL = `
WITH c AS (
	UPDATE orders SET status = 'CANCELLED', updated_at = now()
	WHERE status = 'PENDING_PAYMENT' AND id IN (%s)
	RETURNING id, user_id, flash_sale_id
)
INSERT INTO outbox (aggregate_id, event_type, payload)
SELECT c.id, 'OrderCancelled', jsonb_build_object(
	'event_id', c.id::text || ':cancelled', 'type', 'OrderCancelled', 'order_id', c.id,
	'user_id', c.user_id, 'flash_sale_id', c.flash_sale_id, 'product_id', i.product_id,
	'quantity', i.quantity, 'unit_price', i.unit_price)
FROM c JOIN order_items i ON i.order_id = c.id`

func (r OrderRepo) Cancel(ctx context.Context, id, userID string) (bool, error) {
	tag, err := r.DB.Exec(ctx, fmt.Sprintf(cancelSQL,
		`SELECT id FROM orders WHERE id::text = $1 AND user_id = $2`), id, userID)
	return tag.RowsAffected() > 0, err
}

func (r OrderRepo) ExpireDue(ctx context.Context, limit int) (int64, error) {
	tag, err := r.DB.Exec(ctx, fmt.Sprintf(cancelSQL, `SELECT id FROM orders
		WHERE status = 'PENDING_PAYMENT' AND expires_at <= now()
		ORDER BY expires_at LIMIT $1 FOR UPDATE SKIP LOCKED`), limit)
	return tag.RowsAffected(), err
}

func (r OrderRepo) Pending(ctx context.Context, limit int) ([]domain.OutboxMessage, error) {
	rows, err := r.DB.Query(ctx, `SELECT id, aggregate_id::text, payload::text FROM outbox
		WHERE published_at IS NULL ORDER BY id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.OutboxMessage, error) {
		var m domain.OutboxMessage
		var payload string
		err := row.Scan(&m.ID, &m.Key, &payload)
		m.Payload = []byte(payload)
		return m, err
	})
}

func (r OrderRepo) MarkPublished(ctx context.Context, ids []int64) error {
	_, err := r.DB.Exec(ctx, `UPDATE outbox SET published_at = now() WHERE id = ANY($1)`, ids)
	return err
}

func (r OrderRepo) Get(ctx context.Context, id, userID string) (domain.Order, error) {
	var o domain.Order
	err := r.DB.QueryRow(ctx, `
		SELECT o.id::text, o.user_id, o.flash_sale_id::text, i.product_id::text, i.quantity, i.unit_price, o.status, o.expires_at
		FROM orders o JOIN order_items i ON i.order_id = o.id
		WHERE o.id::text = $1 AND o.user_id = $2`, id, userID).
		Scan(&o.ID, &o.UserID, &o.FlashSaleID, &o.ProductID, &o.Quantity, &o.UnitPrice, &o.Status, &o.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return o, domain.ErrNotFound
	}
	return o, err
}
