package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twmb/franz-go/pkg/kgo"

	"flashsale/pkg/shared/config"
	"flashsale/pkg/shared/consumer"
	"flashsale/pkg/shared/events"
	"flashsale/pkg/shared/health"
	"flashsale/pkg/shared/server"
	delivery "flashsale/services/order-service/internal/delivery/http"
	"flashsale/services/order-service/internal/repository/inventory"
	"flashsale/services/order-service/internal/repository/kafka"
	"flashsale/services/order-service/internal/repository/postgres"
	"flashsale/services/order-service/internal/usecase"
)

func main() {
	if err := run(); err != nil {
		slog.Error("service berhenti", "err", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	db, err := pgxpool.New(ctx, config.Get("DB_URL", "postgres://orders:flashsale_dev@localhost:15434/order_db"))
	if err != nil {
		return err
	}
	defer db.Close()
	kc, err := kgo.NewClient(
		kgo.SeedBrokers(config.Get("KAFKA_ADDR", "localhost:19092")),
		kgo.ConsumerGroup("order-service"),
		kgo.ConsumeTopics(events.TopicOrders),
		kgo.DisableAutoCommit(),
	)
	if err != nil {
		return err
	}
	defer kc.Close()

	repo := postgres.OrderRepo{DB: db}
	jobs := usecase.Jobs{Repo: repo, Outbox: repo, Publisher: kafka.Publisher{Client: kc}}
	c := consumer.Consumer{Client: kc, Handle: usecase.Persist{Repo: repo}.Handle, DeadLetter: consumer.DeadLetterTo(kc)}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); c.Run(ctx) }()
	go func() { defer wg.Done(); jobs.Run(ctx, time.Second) }()

	mux := http.NewServeMux()
	mux.Handle("GET /health", health.Handler("order-service", map[string]string{
		"postgres": config.Get("DB_ADDR", "localhost:15434"),
		"kafka":    config.Get("KAFKA_ADDR", "localhost:19092"),
	}))
	delivery.Register(mux, usecase.Orders{
		Inventory: inventory.New(config.Get("INVENTORY_URL", "http://localhost:8081")), Repo: repo})

	err = server.Run(":"+config.Get("PORT", "8082"), mux)
	stop()
	wg.Wait()
	return err
}
