package domain

import (
	"context"

	"flashsale/pkg/shared/events"
)

// Ledger mencatat stok terjual di inventory_db. Kedua operasi idempoten.
type Ledger interface {
	RecordReserved(ctx context.Context, e events.Order) error
	RecordReleased(ctx context.Context, e events.Order) error
}
