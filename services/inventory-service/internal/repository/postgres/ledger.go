package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"flashsale/pkg/shared/events"
)

type Ledger struct{ DB *pgxpool.Pool }

func (l Ledger) RecordReserved(ctx context.Context, e events.Order) error {
	return permanent(pgx.BeginFunc(ctx, l.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO stock_ledger (order_id, flash_sale_id, quantity, state)
			VALUES ($1, $2, $3, 'RESERVED') ON CONFLICT (order_id) DO NOTHING`, e.OrderID, e.FlashSaleID, e.Quantity)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		// CHECK sold_count <= total_stock menolak overselling di sini.
		_, err = tx.Exec(ctx, `UPDATE flash_sales SET sold_count = sold_count + $2 WHERE id = $1`, e.FlashSaleID, e.Quantity)
		return err
	}))
}

func (l Ledger) RecordReleased(ctx context.Context, e events.Order) error {
	return permanent(pgx.BeginFunc(ctx, l.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE stock_ledger SET state = 'RELEASED', updated_at = now()
			WHERE order_id = $1 AND state = 'RESERVED'`, e.OrderID)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE flash_sales f SET sold_count = f.sold_count - l.quantity
			FROM stock_ledger l WHERE l.order_id = $1 AND f.id = l.flash_sale_id`, e.OrderID)
		return err
	}))
}

// Kelas 22 (data tidak valid) dan 23 (pelanggaran constraint) percuma diulang.
func permanent(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && (pg.Code[:2] == "22" || pg.Code[:2] == "23") {
		return fmt.Errorf("%w: %s", events.ErrPermanent, pg.Message)
	}
	return err
}
