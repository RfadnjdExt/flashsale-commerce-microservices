// Package kafka mengonsumsi orders.events dan menyimpan order.
package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"flashsale/pkg/shared/events"
	"flashsale/services/order-service/internal/domain"
)

type Worker struct {
	Client     *kgo.Client // consumer group, auto-commit dimatikan
	Repo       domain.OrderRepository
	DeadLetter func(ctx context.Context, key, value []byte, reason error) error
}

// handle mengembalikan nil bila pesan boleh di-commit.
func (w Worker) handle(ctx context.Context, key, value []byte) error {
	var e events.Order
	err := json.Unmarshal(value, &e)
	switch {
	case err != nil:
		err = fmt.Errorf("%w: %v", domain.ErrPermanent, err)
	case e.Type != events.OrderCreated:
		return nil
	default:
		err = w.Repo.Save(ctx, domain.Order{ID: e.OrderID, UserID: e.UserID, FlashSaleID: e.FlashSaleID,
			ProductID: e.ProductID, Quantity: e.Quantity, UnitPrice: e.UnitPrice, ExpiresAt: e.ExpiresAt})
	}
	if errors.Is(err, domain.ErrPermanent) {
		slog.Warn("pesan dikirim ke DLQ", "key", string(key), "err", err)
		return w.DeadLetter(ctx, key, value, err)
	}
	return err
}

// retry mengulang error sementara sampai berhasil atau service dimatikan.
func (w Worker) retry(ctx context.Context, key, value []byte) bool {
	wait := 100 * time.Millisecond
	for ctx.Err() == nil {
		err := w.handle(ctx, key, value)
		if err == nil {
			return true
		}
		slog.Error("gagal memproses, akan diulang", "err", err)
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
		wait = min(wait*2, 5*time.Second)
	}
	return false
}

func (w Worker) Run(ctx context.Context) {
	for ctx.Err() == nil {
		f := w.Client.PollRecords(ctx, 100)
		f.EachError(func(topic string, _ int32, err error) {
			if ctx.Err() == nil {
				slog.Error("poll gagal", "topic", topic, "err", err)
			}
		})
		var done []*kgo.Record
		for _, r := range f.Records() {
			if !w.retry(ctx, r.Key, r.Value) {
				break
			}
			done = append(done, r)
		}
		if len(done) == 0 {
			continue
		}
		// Tetap commit saat shutdown; bila gagal, pesan diproses ulang (idempoten).
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		if err := w.Client.CommitRecords(cctx, done...); err != nil {
			slog.Error("commit offset gagal", "err", err)
		}
		cancel()
	}
}
