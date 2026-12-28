// Package redisstore mengimplementasikan StockStore dan Outbox di Redis.
package redisstore

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"flashsale/services/inventory-service/internal/domain"
)

var (
	//go:embed reserve.lua
	reserveSrc string
	//go:embed release.lua
	releaseSrc string
	//go:embed load.lua
	loadSrc string

	reserveScript = redis.NewScript(reserveSrc)
	releaseScript = redis.NewScript(releaseSrc)
	loadScript    = redis.NewScript(loadSrc)
)

const group, consumer = "relay", "relay-1"

type Store struct {
	rdb    *redis.Client
	stream string
}

func New(rdb *redis.Client, stream string) *Store { return &Store{rdb, stream} }

// Hash tag {id} menaruh key satu sale di slot yang sama.
func keys(saleID string) []string {
	p := "fs:{" + saleID + "}:"
	return []string{p + "meta", p + "buyers", p + "reservations", p + "cancelled"}
}

func (s *Store) Load(ctx context.Context, sale domain.Sale) (bool, error) {
	n, err := loadScript.Run(ctx, s.rdb, keys(sale.ID)[:1],
		sale.Stock, sale.Price, sale.ProductID, sale.StartsAt.Unix(), sale.EndsAt.Unix()).Int()
	return n == 1, err
}

func (s *Store) Reserve(ctx context.Context, r domain.ReserveRequest, eventID string, exp time.Time) ([]byte, error) {
	res, err := reserveScript.Run(ctx, s.rdb, append(keys(r.FlashSaleID), s.stream),
		r.OrderID, r.UserID, r.FlashSaleID, eventID, exp.Format(time.RFC3339Nano)).Slice()
	if err != nil {
		return nil, err
	}
	switch code, _ := res[0].(int64); code {
	case 1:
		event, ok := res[1].(string)
		if !ok {
			return nil, errors.New("balasan script tidak valid")
		}
		return []byte(event), nil
	case -1:
		return nil, domain.ErrSoldOut
	case -2:
		return nil, domain.ErrAlreadyOwned
	case -3:
		return nil, domain.ErrSaleInactive
	case -4:
		return nil, domain.ErrCancelled
	default:
		return nil, fmt.Errorf("kode script tidak dikenal: %d", code)
	}
}

func (s *Store) Release(ctx context.Context, saleID, orderID string) (bool, error) {
	n, err := releaseScript.Run(ctx, s.rdb, keys(saleID), orderID).Int()
	return n == 1, err
}

func (s *Store) Fetch(ctx context.Context) ([]domain.OutboxMessage, error) {
	// "0" = pesan pending milik consumer ini, ">" = pesan baru.
	msgs, err := s.read(ctx, "0", -1)
	if err == nil && len(msgs) == 0 {
		msgs, err = s.read(ctx, ">", time.Second)
	}
	if err != nil && strings.HasPrefix(err.Error(), "NOGROUP") {
		err = s.rdb.XGroupCreateMkStream(ctx, s.stream, group, "0").Err()
		return nil, err
	}
	return msgs, err
}

func (s *Store) read(ctx context.Context, from string, block time.Duration) ([]domain.OutboxMessage, error) {
	res, err := s.rdb.XReadGroup(ctx, &redis.XReadGroupArgs{
		Group: group, Consumer: consumer, Streams: []string{s.stream, from}, Count: 100, Block: block,
	}).Result()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []domain.OutboxMessage
	for _, st := range res {
		for _, m := range st.Messages {
			key, _ := m.Values["key"].(string)
			payload, _ := m.Values["payload"].(string)
			out = append(out, domain.OutboxMessage{ID: m.ID, Key: key, Payload: []byte(payload)})
		}
	}
	return out, nil
}

func (s *Store) Ack(ctx context.Context, ids ...string) error {
	_, err := s.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.XAck(ctx, s.stream, group, ids...)
		p.XDel(ctx, s.stream, ids...)
		return nil
	})
	return err
}
