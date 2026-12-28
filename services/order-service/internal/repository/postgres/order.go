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
