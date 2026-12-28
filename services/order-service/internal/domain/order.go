package domain

import (
	"context"
	"errors"
	"time"

	"flashsale/pkg/shared/events"
)

type Status string

const (
	PendingPayment Status = "PENDING_PAYMENT"
	Paid           Status = "PAID"
	Cancelled      Status = "CANCELLED"
)

var (
	ErrNotFound   = errors.New("order tidak ditemukan")
	ErrNotPayable = errors.New("order tidak bisa dibayar (batal, lunas, atau kedaluwarsa)")
	// ErrPermanent: pesan yang percuma diulang (masuk DLQ).
	ErrPermanent = events.ErrPermanent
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
	// Pay dan Cancel hanya berlaku dari PENDING_PAYMENT.
	Pay(ctx context.Context, orderID, userID string) (bool, error)
	// Cancel dan ExpireDue menulis outbox dalam transaksi yang sama.
	Cancel(ctx context.Context, orderID, userID string) (bool, error)
	ExpireDue(ctx context.Context, limit int) (int64, error)
}

type OutboxMessage struct {
	ID      int64
	Key     string
	Payload []byte
}

type Outbox interface {
	Pending(ctx context.Context, limit int) ([]OutboxMessage, error)
	MarkPublished(ctx context.Context, ids []int64) error
}

type Publisher interface {
	Publish(ctx context.Context, msgs []OutboxMessage) error
}
