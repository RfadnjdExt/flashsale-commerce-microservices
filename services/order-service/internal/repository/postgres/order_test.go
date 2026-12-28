package postgres

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"flashsale/services/order-service/internal/domain"
)

func uuid() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func TestSaveIdempotentAndPermanentErrors(t *testing.T) {
	url := os.Getenv("TEST_ORDER_DB_URL")
	if url == "" {
		t.Skip("TEST_ORDER_DB_URL belum diisi")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := OrderRepo{db}
	o := domain.Order{ID: uuid(), UserID: "test-user", FlashSaleID: uuid(), ProductID: uuid(),
		Quantity: 1, UnitPrice: 1000, ExpiresAt: time.Now().Add(time.Minute)}
	defer db.Exec(ctx, "DELETE FROM orders WHERE flash_sale_id = $1", o.FlashSaleID)

	for i := 0; i < 2; i++ {
		if err := r.Save(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := r.Get(ctx, o.ID, o.UserID); err != nil || got.UnitPrice != 1000 {
		t.Fatal(got, err)
	}
	if _, err := r.Get(ctx, o.ID, "orang-lain"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("order user lain tidak boleh terbaca", err)
	}
	dup := o
	dup.ID = uuid() // user sama, sale sama
	if err := r.Save(ctx, dup); !errors.Is(err, domain.ErrPermanent) {
		t.Fatal("harus permanen:", err)
	}
	dup.ID = "bukan-uuid"
	if err := r.Save(ctx, dup); !errors.Is(err, domain.ErrPermanent) {
		t.Fatal("harus permanen:", err)
	}
}

func TestPayAndCancelAreExclusive(t *testing.T) {
	url := os.Getenv("TEST_ORDER_DB_URL")
	if url == "" {
		t.Skip("TEST_ORDER_DB_URL belum diisi")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := OrderRepo{db}
	sale := uuid()
	newOrder := func(user string, ttl time.Duration) domain.Order {
		o := domain.Order{ID: uuid(), UserID: user, FlashSaleID: sale, ProductID: uuid(),
			Quantity: 1, UnitPrice: 1000, ExpiresAt: time.Now().Add(ttl)}
		if err := r.Save(ctx, o); err != nil {
			t.Fatal(err)
		}
		return o
	}
	defer db.Exec(ctx, "DELETE FROM orders WHERE flash_sale_id = $1", sale)

	paid := newOrder("a", time.Minute)
	if ok, err := r.Pay(ctx, paid.ID, "a"); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if ok, _ := r.Cancel(ctx, paid.ID, "a"); ok {
		t.Fatal("order lunas tidak boleh dibatalkan")
	}
	late := newOrder("b", -time.Minute)
	if ok, _ := r.Pay(ctx, late.ID, "b"); ok {
		t.Fatal("order kedaluwarsa tidak boleh dibayar")
	}
	// Sweeper yang sedang berjalan boleh mendahului, jadi cek hasil akhirnya.
	for n := int64(1); n > 0; {
		if n, err = r.ExpireDue(ctx, 100); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(200 * time.Millisecond)
	var status string
	var events int
	err = db.QueryRow(ctx, `SELECT status, (SELECT count(*) FROM outbox WHERE aggregate_id = o.id)
		FROM orders o WHERE id = $1`, late.ID).Scan(&status, &events)
	if err != nil || status != "CANCELLED" || events != 1 {
		t.Fatal(status, events, err)
	}
}
