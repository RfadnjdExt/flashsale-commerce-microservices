package redisstore

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"flashsale/services/inventory-service/internal/domain"
)

// setup memakai DB 15 dan key unik agar tidak menyentuh data aplikasi.
func setup(t *testing.T, stock int) (*Store, *redis.Client, string) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("TEST_REDIS_ADDR belum diisi")
	}
	rdb := redis.NewClient(&redis.Options{Addr: addr, DB: 15, PoolSize: 100, PoolTimeout: time.Minute, ReadTimeout: time.Minute})
	id := fmt.Sprintf("test-%d", time.Now().UnixNano())
	s := New(rdb, "test:outbox:"+id)
	t.Cleanup(func() {
		rdb.Del(context.Background(), append(keys(id), s.stream)...)
		rdb.Close()
	})
	loaded, err := s.Load(context.Background(), domain.Sale{ID: id, ProductID: "p", Price: 999000, Stock: stock,
		StartsAt: time.Now().Add(-time.Minute), EndsAt: time.Now().Add(time.Hour)})
	if err != nil || !loaded {
		t.Fatalf("load: %v %v", loaded, err)
	}
	return s, rdb, id
}

func reserve(s *Store, sale, order, user string) error {
	_, err := s.Reserve(context.Background(), domain.ReserveRequest{OrderID: order, UserID: user, FlashSaleID: sale},
		"e-"+order, time.Now().Add(time.Minute))
	return err
}

func stockOf(t *testing.T, rdb *redis.Client, id string) int {
	n, err := rdb.HGet(context.Background(), keys(id)[0], "stock").Int()
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestNoOversell(t *testing.T) {
	s, rdb, id := setup(t, 100)
	var ok, soldOut, other atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 5000; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			switch err := reserve(s, id, fmt.Sprint("o", i), fmt.Sprint("u", i)); {
			case err == nil:
				ok.Add(1)
			case errors.Is(err, domain.ErrSoldOut):
				soldOut.Add(1)
			default:
				other.Add(1)
			}
		}(i)
	}
	wg.Wait()
	events := rdb.XLen(context.Background(), s.stream).Val()
	t.Logf("berhasil=%d habis=%d error=%d stok=%d event=%d", ok.Load(), soldOut.Load(), other.Load(), stockOf(t, rdb, id), events)
	if ok.Load() != 100 || soldOut.Load() != 4900 || stockOf(t, rdb, id) != 0 || events != 100 {
		t.Fatal("hasil tidak sesuai")
	}
}

func TestOnePerUserAndRetry(t *testing.T) {
	s, rdb, id := setup(t, 10)
	var ok atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if reserve(s, id, fmt.Sprint("o", i), "sama") == nil {
				ok.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if ok.Load() != 1 || stockOf(t, rdb, id) != 9 {
		t.Fatalf("berhasil=%d stok=%d", ok.Load(), stockOf(t, rdb, id))
	}
	for i := 0; i < 2; i++ { // retry order yang sama tidak memotong stok lagi
		if err := reserve(s, id, "r", "lain"); err != nil {
			t.Fatal(err)
		}
	}
	if stockOf(t, rdb, id) != 8 {
		t.Fatal("retry memotong stok dua kali")
	}
}

func TestReleaseIdempotentAndWarmUpKeepsStock(t *testing.T) {
	s, rdb, id := setup(t, 1)
	if err := reserve(s, id, "o1", "u1"); err != nil {
		t.Fatal(err)
	}
	loaded, err := s.Load(context.Background(), domain.Sale{ID: id, Stock: 1, EndsAt: time.Now().Add(time.Hour)})
	if err != nil || loaded || stockOf(t, rdb, id) != 0 {
		t.Fatal("warm-up ulang mengubah stok")
	}
	var released atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ok, _ := s.Release(context.Background(), id, "o1"); ok {
				released.Add(1)
			}
		}()
	}
	wg.Wait()
	if released.Load() != 1 || stockOf(t, rdb, id) != 1 {
		t.Fatalf("released=%d stok=%d", released.Load(), stockOf(t, rdb, id))
	}
	if err := reserve(s, id, "o1", "u1"); !errors.Is(err, domain.ErrCancelled) || stockOf(t, rdb, id) != 1 {
		t.Fatal("order batal tidak boleh memotong stok lagi:", err)
	}
}
