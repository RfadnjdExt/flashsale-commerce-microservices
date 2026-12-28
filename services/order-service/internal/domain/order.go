package domain

import (
	"context"
	"time"
)

type Status string

const (
	PendingPayment Status = "PENDING_PAYMENT"
	Paid           Status = "PAID"
	Cancelled      Status = "CANCELLED"
)

type Order struct {
	ID, UserID, FlashSaleID, IdempotencyKey string
	Status                                  Status
	TotalAmount                             int64
	ExpiresAt                               time.Time
}

// OrderRepository adalah port ke order_db.
type OrderRepository interface {
	// Save harus idempoten karena Kafka bersifat at-least-once.
	Save(ctx context.Context, o Order) error
	// Cancel hanya berlaku bila status masih PENDING_PAYMENT, dan menulis outbox.
	Cancel(ctx context.Context, orderID string) (bool, error)
}
