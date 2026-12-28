package usecase

import (
	"context"
	"encoding/json"
	"fmt"

	"flashsale/pkg/shared/events"
	"flashsale/services/inventory-service/internal/domain"
)

// Settle menyelaraskan inventory dengan event order.
type Settle struct {
	Ledger domain.Ledger
	Stock  domain.StockStore
}

func (s Settle) Handle(ctx context.Context, value []byte) error {
	var e events.Order
	if err := json.Unmarshal(value, &e); err != nil {
		return fmt.Errorf("%w: %v", events.ErrPermanent, err)
	}
	switch e.Type {
	case events.OrderCreated:
		return s.Ledger.RecordReserved(ctx, e)
	case events.OrderCancelled:
		// DB dulu, lalu Redis. Bila Redis gagal, pesan diulang dan DB menjadi no-op.
		if err := s.Ledger.RecordReleased(ctx, e); err != nil {
			return err
		}
		_, err := s.Stock.Release(ctx, e.FlashSaleID, e.OrderID)
		return err
	}
	return nil
}
