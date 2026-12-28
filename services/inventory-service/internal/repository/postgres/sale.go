package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"flashsale/services/inventory-service/internal/domain"
)

type SaleRepo struct{ DB *pgxpool.Pool }

func (r SaleRepo) Get(ctx context.Context, id string) (domain.Sale, error) {
	s := domain.Sale{ID: id}
	err := r.DB.QueryRow(ctx, `
		SELECT product_id::text, sale_price, total_stock - sold_count, starts_at, ends_at
		FROM flash_sales WHERE id::text = $1`, id).
		Scan(&s.ProductID, &s.Price, &s.Stock, &s.StartsAt, &s.EndsAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, domain.ErrSaleNotFound
	}
	return s, err
}
