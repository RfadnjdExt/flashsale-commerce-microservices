package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"flashsale/pkg/shared/events"
	"flashsale/services/order-service/internal/domain"
)

// Persist menyimpan order dari event OrderCreated.
type Persist struct{ Repo domain.OrderRepository }

func (p Persist) Handle(ctx context.Context, value []byte) error {
	var e events.Order
	if err := json.Unmarshal(value, &e); err != nil {
		return fmt.Errorf("%w: %v", domain.ErrPermanent, err)
	}
	if e.Type != events.OrderCreated {
		return nil
	}
	return p.Repo.Save(ctx, domain.Order{ID: e.OrderID, UserID: e.UserID, FlashSaleID: e.FlashSaleID,
		ProductID: e.ProductID, Quantity: e.Quantity, UnitPrice: e.UnitPrice, ExpiresAt: e.ExpiresAt})
}

// Jobs membatalkan order kedaluwarsa dan mengirim outbox. Satu instance saja.
type Jobs struct {
	Repo      domain.OrderRepository
	Outbox    domain.Outbox
	Publisher domain.Publisher
}

func (j Jobs) Step(ctx context.Context) error {
	n, err := j.Repo.ExpireDue(ctx, 100)
	if err != nil {
		return err
	}
	if n > 0 {
		slog.Info("order kedaluwarsa dibatalkan", "jumlah", n)
	}
	for {
		msgs, err := j.Outbox.Pending(ctx, 100)
		if err != nil || len(msgs) == 0 {
			return err
		}
		if err := j.Publisher.Publish(ctx, msgs); err != nil {
			return err
		}
		ids := make([]int64, len(msgs))
		for i, m := range msgs {
			ids[i] = m.ID
		}
		if err := j.Outbox.MarkPublished(ctx, ids); err != nil {
			return err
		}
	}
}

func (j Jobs) Run(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := j.Step(ctx); err != nil && ctx.Err() == nil {
				slog.Error("job gagal, akan diulang", "err", err)
			}
		}
	}
}
