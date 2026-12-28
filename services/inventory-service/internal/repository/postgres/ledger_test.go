package postgres

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"flashsale/pkg/shared/events"
)

func uuid() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func TestLedgerIdempotentAndCapped(t *testing.T) {
	url := os.Getenv("TEST_INVENTORY_DB_URL")
	if url == "" {
		t.Skip("TEST_INVENTORY_DB_URL belum diisi")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	product, sale := uuid(), uuid()
	exec := func(q string, args ...any) {
		if _, err := db.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO products (id, sku, name, price, stock) VALUES ($1, $2, 'test', 1, 1)`, product, "test-"+product)
	exec(`INSERT INTO flash_sales (id, product_id, sale_price, total_stock, starts_at, ends_at)
		VALUES ($1, $2, 1, 1, now(), now() + interval '1 hour')`, sale, product)
	defer func() {
		exec(`DELETE FROM stock_ledger WHERE flash_sale_id = $1`, sale)
		exec(`DELETE FROM flash_sales WHERE id = $1`, sale)
		exec(`DELETE FROM products WHERE id = $1`, product)
	}()
	sold := func() (n int) {
		if err := db.QueryRow(ctx, `SELECT sold_count FROM flash_sales WHERE id = $1`, sale).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	l := Ledger{db}
	e := events.Order{OrderID: uuid(), FlashSaleID: sale, Quantity: 1}
	for i := 0; i < 2; i++ {
		if err := l.RecordReserved(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	if sold() != 1 {
		t.Fatal("event ganda dihitung dua kali")
	}
	over := events.Order{OrderID: uuid(), FlashSaleID: sale, Quantity: 1}
	if err := l.RecordReserved(ctx, over); !errors.Is(err, events.ErrPermanent) {
		t.Fatal("melebihi stok harus ditolak:", err)
	}
	for i := 0; i < 2; i++ {
		if err := l.RecordReleased(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	if sold() != 0 {
		t.Fatal("release tidak idempoten")
	}
}
