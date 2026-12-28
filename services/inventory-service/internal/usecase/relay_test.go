package usecase

import (
	"context"
	"errors"
	"testing"

	"flashsale/services/inventory-service/internal/domain"
)

type fakeOutbox struct{ acked int }

func (f *fakeOutbox) Fetch(context.Context) ([]domain.OutboxMessage, error) {
	return []domain.OutboxMessage{{ID: "1-0", Key: "o1"}}, nil
}
func (f *fakeOutbox) Ack(_ context.Context, ids ...string) error { f.acked += len(ids); return nil }

type fakePublisher struct{ err error }

func (f fakePublisher) Publish(context.Context, []domain.OutboxMessage) error { return f.err }

func TestRelayAcksOnlyAfterPublish(t *testing.T) {
	out := &fakeOutbox{}
	if err := (Relay{out, fakePublisher{errors.New("broker mati")}}).Step(context.Background()); err == nil {
		t.Fatal("seharusnya error")
	}
	if out.acked != 0 {
		t.Fatal("pesan di-ack padahal publish gagal")
	}
	if err := (Relay{out, fakePublisher{}}).Step(context.Background()); err != nil || out.acked != 1 {
		t.Fatalf("err=%v acked=%d", err, out.acked)
	}
}
