package domain

import (
	"context"
	"errors"
)

var (
	ErrSoldOut      = errors.New("stok habis")
	ErrAlreadyOwned = errors.New("user sudah membeli")
	ErrSaleInactive = errors.New("flash sale tidak aktif")
)

type Reservation struct {
	OrderID, UserID, FlashSaleID string
}

// StockStore adalah port ke stok real-time (Redis + Lua).
type StockStore interface {
	Load(ctx context.Context, flashSaleID string, stock int) error
	// Reserve harus atomik: cek, kurangi stok, dan tulis outbox sekaligus.
	Reserve(ctx context.Context, r Reservation) error
	// Release harus idempoten.
	Release(ctx context.Context, r Reservation) error
}
