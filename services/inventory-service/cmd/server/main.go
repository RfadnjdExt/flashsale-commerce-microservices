package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/twmb/franz-go/pkg/kgo"

	"flashsale/pkg/shared/config"
	"flashsale/pkg/shared/consumer"
	"flashsale/pkg/shared/events"
	"flashsale/pkg/shared/health"
	"flashsale/pkg/shared/server"
	delivery "flashsale/services/inventory-service/internal/delivery/http"
	"flashsale/services/inventory-service/internal/repository/kafka"
	"flashsale/services/inventory-service/internal/repository/postgres"
	"flashsale/services/inventory-service/internal/repository/redisstore"
	"flashsale/services/inventory-service/internal/usecase"
)

func main() {
	if err := run(); err != nil {
		slog.Error("service berhenti", "err", err)
		os.Exit(1)
	}
}

func run() error {
	ttl, err := time.ParseDuration(config.Get("RESERVATION_TTL", "15m"))
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	db, err := pgxpool.New(ctx, config.Get("DB_URL", "postgres://inventory:flashsale_dev@localhost:15433/inventory_db"))
	if err != nil {
		return err
	}
	defer db.Close()
	rdb := redis.NewClient(&redis.Options{Addr: config.Get("REDIS_ADDR", "localhost:6379"), PoolSize: 64, MinIdleConns: 64}) // dibuka sebelum lonjakan datang
	defer rdb.Close()
	kc, err := kgo.NewClient(kgo.SeedBrokers(config.Get("KAFKA_ADDR", "localhost:19092")),
		kgo.RecordDeliveryTimeout(10*time.Second))
	if err != nil {
		return err
	}
	defer kc.Close()

	sub, err := kgo.NewClient(
		kgo.SeedBrokers(config.Get("KAFKA_ADDR", "localhost:19092")),
		kgo.ConsumerGroup("inventory-service"),
		kgo.ConsumeTopics(events.TopicOrders),
		kgo.DisableAutoCommit(),
	)
	if err != nil {
		return err
	}
	defer sub.Close()

	store := redisstore.New(rdb, "fs:outbox")
	settle := usecase.Settle{Ledger: postgres.Ledger{DB: db}, Stock: store}
	consumerDone := make(chan struct{})
	go func() {
		defer close(consumerDone)
		consumer.Consumer{Client: sub, Handle: settle.Handle, DeadLetter: consumer.DeadLetterTo(kc)}.Run(ctx)
	}()
	relayDone := make(chan struct{})
	go func() {
		defer close(relayDone)
		usecase.Relay{Outbox: store, Publisher: kafka.Publisher{Client: kc, Topic: events.TopicOrders}}.Run(ctx)
	}()

	mux := http.NewServeMux()
	mux.Handle("GET /health", health.Handler("inventory-service", map[string]string{
		"postgres": config.Get("DB_ADDR", "localhost:15433"),
		"redis":    config.Get("REDIS_ADDR", "localhost:6379"),
		"kafka":    config.Get("KAFKA_ADDR", "localhost:19092"),
	}))
	delivery.Register(mux, usecase.Inventory{Sales: postgres.SaleRepo{DB: db}, Stock: store, TTL: ttl},
		config.Get("ADMIN_TOKEN", "dev-admin-token"))

	err = server.Run(":"+config.Get("PORT", "8081"), mux)
	stop()
	<-relayDone
	<-consumerDone
	return err
}
