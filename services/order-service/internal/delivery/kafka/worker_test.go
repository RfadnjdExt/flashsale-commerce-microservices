package kafka

import (
	"context"
	"errors"
	"testing"

	"flashsale/services/order-service/internal/domain"
)

type repo struct{ errs []error }

func (r *repo) Save(context.Context, domain.Order) error {
	if len(r.errs) == 0 {
		return nil
	}
	err := r.errs[0]
	r.errs = r.errs[1:]
	return err
}
func (r *repo) Get(context.Context, string, string) (domain.Order, error) { return domain.Order{}, nil }

func TestRetryAndDeadLetter(t *testing.T) {
	dead := 0
	rp := &repo{errs: []error{errors.New("db mati"), nil, domain.ErrPermanent}}
	w := Worker{Repo: rp, DeadLetter: func(context.Context, []byte, []byte, error) error { dead++; return nil }}
	msg := []byte(`{"type":"OrderCreated"}`)

	if !w.retry(context.Background(), nil, msg) || dead != 0 {
		t.Fatal("error sementara harus diulang, bukan ke DLQ")
	}
	if !w.retry(context.Background(), nil, msg) || dead != 1 {
		t.Fatal("error permanen harus ke DLQ")
	}
	if !w.retry(context.Background(), nil, []byte("rusak")) || dead != 2 {
		t.Fatal("JSON rusak harus ke DLQ")
	}
}
