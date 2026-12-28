package main

import (
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"time"

	"flashsale/pkg/shared/config"
	"flashsale/pkg/shared/health"
	"flashsale/pkg/shared/server"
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

func main() {
	inventory := proxy(config.Get("INVENTORY_URL", "http://localhost:8081"))
	order := proxy(config.Get("ORDER_URL", "http://localhost:8082"))

	mux := http.NewServeMux()
	mux.Handle("GET /health", health.Handler("api-gateway", map[string]string{
		"redis": config.Get("REDIS_ADDR", "localhost:6379"),
	}))
	// TODO tahap 2: rate limiter Redis (token bucket) membungkus route di bawah.
	mux.Handle("/api/v1/products", inventory)
	mux.Handle("/api/v1/products/", inventory)
	mux.Handle("/api/v1/flash-sales/", inventory)
	mux.Handle("/api/v1/checkout", order)
	mux.Handle("/api/v1/orders/", order)

	if err := server.Run(":"+config.Get("PORT", "8080"), mux); err != nil {
		slog.Error("server error", "err", err)
		os.Exit(1)
	}
}
