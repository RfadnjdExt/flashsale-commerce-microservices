package redisstore

import (
	"context"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"flashsale/services/api-gateway/internal/domain"
)

func TestTokenBucket(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("TEST_REDIS_ADDR belum diisi")
	}
	rdb := redis.NewClient(&redis.Options{Addr: addr, DB: 15})
	defer rdb.Close()
	ctx := context.Background()
	l := Limiter{rdb}
	id := fmt.Sprint(time.Now().UnixNano())
	user := domain.Bucket{Key: "test:user:" + id, Rate: 2, Burst: 5}
	ip := domain.Bucket{Key: "test:ip:" + id, Rate: 0.001, Burst: 7}
	defer rdb.Del(ctx, user.Key, ip.Key)

	var ok atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if allowed, _, err := l.Allow(ctx, ip, user); err == nil && allowed {
				ok.Add(1)
			}
		}()
	}
	wg.Wait()
	// Sedikit isi ulang selama test masih mungkin terjadi.
	if n := ok.Load(); n < 5 || n > 6 {
		t.Fatalf("diizinkan=%d, harap 5", n)
	}
	time.Sleep(600 * time.Millisecond)
	// Penolakan oleh bucket user tidak menghabiskan token IP (masih ada sisa).
	if allowed, _, err := l.Allow(ctx, ip, user); err != nil || !allowed {
		t.Fatal("token harus terisi ulang:", err)
	}
}
