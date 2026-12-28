# flashsale-commerce-microservices

Platform e-commerce flash sale high-throughput: Go, PostgreSQL, Redis, Redpanda.

## Status

| Bagian | Status |
|---|---|
| Struktur monorepo, Compose, Makefile, migrasi | Ada |
| `/health`, graceful shutdown, routing gateway | Ada |
| Inventory: warm-up, Lua reserve/release, outbox relay | Ada |
| Order: checkout, worker idempoten, DLQ | Ada |
| Saga: simulasi bayar, expiry, rollback stok, `sold_count` | Ada |
| Rate limiter | Belum |
| Skrip k6 | Ada, baru bisa lulus setelah checkout diimplementasikan |

Hasil k6 (5.000 VU, 100 stok; Docker 8 CPU, ±3,7 GB, k6 di mesin yang sama), diukur sebelum saga ditambahkan:

| Putaran | Order | Error | p95 | p99 |
|---|---|---|---|---|
| Setelah container dibuat ulang | 100 | 0% | 1,36 s | 1,85 s |
| Putaran kedua | 100 | 0% | 205 ms | 297 ms |

## Quick start

```bash
cp .env.example .env
make up
make migrate
make seed
curl localhost:8080/health
# setelah tahap checkout selesai:
make load-test && make verify
```

## Struktur

```
services/{api-gateway,inventory-service,order-service}/
  cmd/server/          wiring & entrypoint
  internal/domain/     entity & port (tanpa dependensi infrastruktur)
  internal/usecase/    aturan bisnis
  internal/repository/ adapter Postgres/Redis/Kafka
  internal/delivery/   handler HTTP & consumer
pkg/shared/            config, server, health, kontrak event
deployments/           Dockerfile, seed
load-tests/            k6
```

Arah dependensi: delivery/repository → usecase → domain.

## Arsitektur

```mermaid
flowchart LR
  U[User / k6] --> G[API Gateway<br/>rate limit]
  G --> O[Order Service]
  G --> I[Inventory Service]
  O -->|reserve, internal| I
  G -.-> R[(Redis)]
  I -->|Lua| R
  I -->|relay outbox| K[[Redpanda<br/>orders.events]]
  K --> O
  K --> I
  O --> ODB[(order_db)]
  I --> IDB[(inventory_db)]
```

## Alur flash sale

```mermaid
sequenceDiagram
  participant U as User
  participant G as Gateway
  participant O as Order
  participant I as Inventory
  participant R as Redis
  participant K as Redpanda
  participant DB as order_db
  U->>G: POST /api/v1/checkout
  G->>O: lolos rate limit
  O->>I: reserve(order_id, user_id)
  I->>R: EVAL (cek, DECR, XADD outbox)
  alt stok habis
    I-->>O: sold out
    O-->>U: 409
  else berhasil
    I-->>O: reserved
    O-->>U: 202 + order_id
    I->>R: relay membaca stream
    I->>K: OrderCreated
    K->>O: worker consume
    O->>DB: INSERT PENDING_PAYMENT (idempoten)
  end
  Note over O,DB: TTL habis / bayar gagal
  O->>DB: CANCELLED + outbox (satu transaksi)
  O->>K: OrderCancelled
  K->>I: consume
  I->>R: release (idempoten)
```

## Mengapa Redis Lua + Kafka

**Masalahnya** adalah race condition *check-then-act*: dua request membaca `stok = 1`, lalu keduanya membeli.

**Lua script** dijalankan Redis tanpa diselingi perintah lain, sehingga cek dan kurangi stok menjadi satu langkah. `SELECT ... FOR UPDATE` juga benar, tetapi semua request antre pada satu row lock dan bisa menguras connection pool.

**Kafka** meratakan beban: lonjakan ditampung di log, worker menulis ke PostgreSQL sesuai kapasitasnya.

Kafka sendiri **tidak** mencegah overselling; yang mencegah adalah operasi atomik di Redis.

### Celah dual-write

Jika stok dikurangi di Redis lalu proses mati sebelum publish ke Kafka, stok hilang tanpa order. Karena itu Lua script juga menulis event ke **Redis Stream (outbox)** secara atomik, dan relay di Inventory Service yang mem-publish ke Kafka. Ini sengaja berbeda dari desain awal (Order Service yang publish).

### Pertahanan berlapis

- Kafka bersifat at-least-once: `stock_ledger` dan primary key order membuat consumer idempoten.
- `CHECK (sold_count <= total_stock)` menjadi jaring pengaman di database.
- Bayar vs kedaluwarsa: transisi hanya dari `PENDING_PAYMENT` (`UPDATE ... WHERE status`).
- Satu order aktif per user per flash sale.

### Batasan

- Redis memakai `appendfsync always` demi durabilitas, dengan biaya throughput. Replikasi Redis bersifat asinkron sehingga failover bisa kehilangan data; perlu rekonsiliasi dengan database.
- Redis Cluster belum didukung: stream outbox global berada di luar slot key sale.
- Relay harus satu instance. `sold_count` diperbarui secara asinkron; bila data Redis hilang saat consumer tertinggal, warm-up ulang masih bisa overselling.
- `X-User-ID` bisa dipalsukan; produksi perlu JWT. Rate limit yang hanya per IP akan memblokir k6 (satu IP).
- Endpoint warm-up harus dibatasi untuk admin, dan tidak boleh me-reset stok sale yang sedang berjalan.

## Roadmap

1. ~~Inventory: warm-up, Lua reserve/release, outbox relay, test konkurensi.~~
2. ~~Order: checkout, worker + DLQ.~~
3. Saga: simulasi pembayaran, expiry sweeper.
4. Gateway: rate limiter.
5. Load test dan publikasikan hasil terukur.
