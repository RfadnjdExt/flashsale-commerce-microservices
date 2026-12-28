package usecase

import (
	"context"
	"log/slog"
	"time"

	"flashsale/services/inventory-service/internal/domain"
)

// Relay memindahkan outbox ke broker secara at-least-once.
// Jalankan satu instance saja agar urutan event terjaga.
type Relay struct {
	Outbox    domain.Outbox
	Publisher domain.Publisher
}

// Step memproses satu batch. Ack hanya dilakukan setelah publish berhasil.
func (r Relay) Step(ctx context.Context) error {
	msgs, err := r.Outbox.Fetch(ctx)
	if err != nil || len(msgs) == 0 {
		return err
	}
	if err := r.Publisher.Publish(ctx, msgs); err != nil {
		return err
	}
	ids := make([]string, len(msgs))
	for i, m := range msgs {
		ids[i] = m.ID
	}
	return r.Outbox.Ack(ctx, ids...)
}

func (r Relay) Run(ctx context.Context) {
	for ctx.Err() == nil {
		if err := r.Step(ctx); err != nil && ctx.Err() == nil {
			slog.Error("relay gagal, akan diulang", "err", err)
			select {
			case <-ctx.Done():
			case <-time.After(time.Second):
			}
		}
	}
}
