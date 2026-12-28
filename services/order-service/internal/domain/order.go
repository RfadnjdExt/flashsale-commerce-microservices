package domain

import (
	"context"
	"errors"
	"time"
)

type Status string

const (
	PendingPayment Status = "PENDING_PAYMENT"
	Paid           Status = "PAID"
	Cancelled      Status = "CANCELLED"
)

var (
	ErrNotFound = errors.New("order tidak ditemukan")
	// ErrPermanent menandai pesan yang tidak akan berhasil walau diulang (masuk DLQ).
	ErrPermanent = errors.New("data order tidak valid")
)

type Order struct {
	ID          string    `json:"order_id"`
	UserID      string    `json:"user_id"`
	FlashSaleID string    `json:"flash_sale_id"`
	ProductID   string    `json:"product_id"`
	Quantity    int       `json:"quantity"`
	UnitPrice   int64     `json:"unit_price"`
	Status      Status    `json:"status"`
	ExpiresAt   time.Time `json:"expires_at"`
}

// Rejection adalah penolakan bisnis dari Inventory (habis, sudah beli, dll).
type Rejection struct {
	Code    int
	Message string
}

func (r Rejection) Error() string { return r.Message }

type Reserver interface {
	Reserve(ctx context.Context, orderID, userID, saleID string) (Order, error)
}

// OrderRepository adalah port ke order_db.
type OrderRepository interface {
	// Save harus idempoten karena Kafka bersifat at-least-once.
	Save(ctx context.Context, o Order) error
	Get(ctx context.Context, orderID, userID string) (Order, error)
}
