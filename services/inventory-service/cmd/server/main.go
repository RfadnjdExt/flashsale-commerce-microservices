package main

import (
	"log/slog"
	"net/http"
	"os"

	"flashsale/pkg/shared/config"
	"flashsale/pkg/shared/health"
	"flashsale/pkg/shared/server"
)

func main() {
	mux := http.NewServeMux()
	mux.Handle("GET /health", health.Handler("inventory-service", map[string]string{
		"postgres": config.Get("DB_ADDR", "localhost:5432"),
		"redis":    config.Get("REDIS_ADDR", "localhost:6379"),
		"kafka":    config.Get("KAFKA_ADDR", "localhost:19092"),
	}))

	if err := server.Run(":"+config.Get("PORT", "8081"), mux); err != nil {
		slog.Error("server error", "err", err)
		os.Exit(1)
	}
}
