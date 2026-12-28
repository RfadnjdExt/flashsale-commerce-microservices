// Package consumer menjalankan consumer group at-least-once dengan retry dan DLQ.
package consumer

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"flashsale/pkg/shared/events"
)

type Consumer struct {
	Client *kgo.Client // consumer group, auto-commit dimatikan
	// Handle harus idempoten. Error yang membungkus events.ErrPermanent masuk DLQ.
	Handle     func(ctx context.Context, value []byte) error
	DeadLetter func(ctx context.Context, key, value []byte, reason error) error
}

// DeadLetterTo mengirim pesan gagal ke topic DLQ.
func DeadLetterTo(c *kgo.Client) func(context.Context, []byte, []byte, error) error {
	return func(ctx context.Context, key, value []byte, reason error) error {
		return c.ProduceSync(ctx, &kgo.Record{Topic: events.TopicOrdersDLQ, Key: key, Value: value,
			Headers: []kgo.RecordHeader{{Key: "error", Value: []byte(reason.Error())}}}).FirstErr()
	}
}

func (c Consumer) process(ctx context.Context, key, value []byte) error {
	err := c.Handle(ctx, value)
	if errors.Is(err, events.ErrPermanent) {
		slog.Warn("pesan dikirim ke DLQ", "key", string(key), "err", err)
		return c.DeadLetter(ctx, key, value, err)
	}
	return err
}

// retry mengulang error sementara sampai berhasil atau service dimatikan.
func (c Consumer) retry(ctx context.Context, key, value []byte) bool {
	wait := 100 * time.Millisecond
	for ctx.Err() == nil {
		err := c.process(ctx, key, value)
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

func (c Consumer) Run(ctx context.Context) {
	for ctx.Err() == nil {
		f := c.Client.PollRecords(ctx, 100)
		f.EachError(func(topic string, _ int32, err error) {
			if ctx.Err() == nil {
				slog.Error("poll gagal", "topic", topic, "err", err)
			}
		})
		var done []*kgo.Record
		for _, r := range f.Records() {
			if !c.retry(ctx, r.Key, r.Value) {
				break
			}
			done = append(done, r)
		}
		if len(done) == 0 {
			continue
		}
		// Tetap commit saat shutdown; bila gagal, pesan diproses ulang.
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		if err := c.Client.CommitRecords(cctx, done...); err != nil {
			slog.Error("commit offset gagal", "err", err)
		}
		cancel()
	}
}
