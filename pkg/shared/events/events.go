// Package events adalah kontrak event antar-service.
package events

import (
	"errors"
	"time"
)

// ErrPermanent menandai pesan yang tidak akan berhasil walau diulang (masuk DLQ).
var ErrPermanent = errors.New("pesan tidak valid")

const (
	// Satu topic, key = order_id, sehingga urutan event per order terjaga.
	TopicOrders    = "orders.events"
	TopicOrdersDLQ = "orders.events.dlq"

	OrderCreated   = "OrderCreated"
	OrderCancelled = "OrderCancelled"
)

type Order struct {
	EventID     string    `json:"event_id"`
	Type        string    `json:"type"`
	OrderID     string    `json:"order_id"`
	UserID      string    `json:"user_id"`
	FlashSaleID string    `json:"flash_sale_id"`
	ProductID   string    `json:"product_id"`
	Quantity    int       `json:"quantity"`
	UnitPrice   int64     `json:"unit_price"`
	ExpiresAt   time.Time `json:"expires_at"`
}
