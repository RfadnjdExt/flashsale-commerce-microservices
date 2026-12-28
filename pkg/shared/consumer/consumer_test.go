package consumer

import (
	"context"
	"errors"
	"testing"

	"flashsale/pkg/shared/events"
)

func TestRetryAndDeadLetter(t *testing.T) {
	dead := 0
	errs := []error{errors.New("db mati"), nil, events.ErrPermanent}
	c := Consumer{
		Handle: func(context.Context, []byte) error {
			err := errs[0]
			errs = errs[1:]
			return err
		},
		DeadLetter: func(context.Context, []byte, []byte, error) error { dead++; return nil },
	}
	if !c.retry(context.Background(), nil, nil) || dead != 0 {
		t.Fatal("error sementara harus diulang, bukan ke DLQ")
	}
	if !c.retry(context.Background(), nil, nil) || dead != 1 {
		t.Fatal("error permanen harus ke DLQ")
	}
}
