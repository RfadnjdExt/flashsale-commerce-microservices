package domain

import (
	"context"
	"errors"
	"time"
)

var (
	ErrSoldOut      = errors.New("stok habis")
	ErrAlreadyOwned = errors.New("user sudah membeli")
	ErrSaleInactive = errors.New("flash sale tidak aktif")
	ErrCancelled    = errors.New("order sudah dibatalkan, pakai Idempotency-Key baru")
	ErrSaleNotFound = errors.New("flash sale tidak ditemukan")
)

type Sale struct {
	ID, ProductID    string
	Price            int64
	Stock            int
	StartsAt, EndsAt time.Time
}

type ReserveRequest struct {
	OrderID     string `json:"order_id"`
	UserID      string `json:"user_id"`
	FlashSaleID string `json:"flash_sale_id"`
}

type OutboxMessage struct {
	ID, Key string
	Payload []byte
}

// SaleRepository membaca sumber kebenaran di inventory_db.
type SaleRepository interface {
	Get(ctx context.Context, saleID string) (Sale, error)
}

// StockStore adalah port ke stok real-time (Redis + Lua).
type StockStore interface {
	// Load tidak pernah menimpa stok yang sudah dimuat.
	Load(ctx context.Context, s Sale) (loaded bool, err error)
	// Reserve harus atomik: cek, kurangi stok, dan tulis outbox sekaligus.
	// Retry dengan order_id yang sama mengembalikan hasil yang sama.
	Reserve(ctx context.Context, r ReserveRequest, eventID string, expiresAt time.Time) (event []byte, err error)
	// Release harus idempoten.
	Release(ctx context.Context, saleID, orderID string) (released bool, err error)
}

// Outbox dan Publisher dipakai relay.
type Outbox interface {
	// Fetch mengembalikan pesan yang belum di-ack lebih dulu.
	Fetch(ctx context.Context) ([]OutboxMessage, error)
	Ack(ctx context.Context, ids ...string) error
}

type Publisher interface {
	Publish(ctx context.Context, msgs []OutboxMessage) error
}
