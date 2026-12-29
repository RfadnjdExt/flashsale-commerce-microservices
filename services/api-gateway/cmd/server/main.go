package main

import (
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"flashsale/pkg/shared/config"
	"flashsale/pkg/shared/health"
	"flashsale/pkg/shared/server"
	delivery "flashsale/services/api-gateway/internal/delivery/http"
	"flashsale/services/api-gateway/internal/domain"
	"flashsale/services/api-gateway/internal/repository/redisstore"
	"flashsale/services/api-gateway/internal/usecase"
)

func proxy(raw string) http.Handler {
	u, err := url.Parse(raw)
	if err != nil {
		panic(err)
	}
	p := httputil.NewSingleHostReverseProxy(u)
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.MaxIdleConnsPerHost = 512
	t.IdleConnTimeout = 30 * time.Second
	p.Transport = t
	return p
}

// number membaca angka positif; nilai tidak valid menghentikan service.
func number(key, fallback string) float64 {
	v, err := strconv.ParseFloat(config.Get(key, fallback), 64)
	if err != nil || v <= 0 {
		slog.Error("konfigurasi tidak valid", "key", key)
		os.Exit(1)
	}
	return v
}

func main() {
	// Limiter punya Redis sendiri tanpa persistensi, agar tidak membebani Redis stok.
	limiterAddr := config.Get("LIMITER_REDIS_ADDR", config.Get("REDIS_ADDR", "localhost:6379"))
	inventory := proxy(config.Get("INVENTORY_URL", "http://localhost:8081"))
	order := proxy(config.Get("ORDER_URL", "http://localhost:8082"))

	secret := []byte(config.Get("JWT_SECRET", ""))
	if len(secret) < 32 {
		slog.Error("JWT_SECRET wajib diisi, minimal 32 byte")
		os.Exit(1)
	}
	verify := func(token string) (string, error) { return usecase.Verify(secret, token, time.Now()) }

	rdb := redis.NewClient(&redis.Options{Addr: limiterAddr, PoolSize: 64, MinIdleConns: 64}) // dibuka sebelum lonjakan datang
	defer rdb.Close()
	limit := usecase.Limit{
		Limiter: redisstore.Limiter{RDB: rdb},
		IP:      domain.Bucket{Rate: number("RATE_IP_RPS", "2000"), Burst: int(number("RATE_IP_BURST", "10000"))},
		User:    domain.Bucket{Rate: number("RATE_USER_RPS", "1"), Burst: int(number("RATE_USER_BURST", "5"))},
	}
	api := http.NewServeMux()
	mux := http.NewServeMux()
	if config.Get("RATE_LIMIT_ENABLED", "true") == "false" {
		slog.Warn("rate limiter dimatikan")
		mux.Handle("/api/", delivery.Authenticate(verify, api))
	} else {
		mux.Handle("/api/", delivery.Authenticate(verify, delivery.RateLimit(limit, api)))
	}
	mux.Handle("GET /health", health.Handler("api-gateway", map[string]string{
		"redis": limiterAddr,
	}))
	api.Handle("/api/v1/products", inventory)
	api.Handle("/api/v1/products/", inventory)
	api.Handle("/api/v1/flash-sales/", inventory)
	api.Handle("/api/v1/checkout", delivery.Require(order))
	api.Handle("/api/v1/orders/", delivery.Require(order))

	if err := server.Run(":"+config.Get("PORT", "8080"), mux); err != nil {
		slog.Error("server error", "err", err)
		os.Exit(1)
	}
}
