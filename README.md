# flashsale-commerce-microservices

[![CI](https://github.com/RfadnjdExt/flashsale-commerce-microservices/actions/workflows/ci.yml/badge.svg)](https://github.com/RfadnjdExt/flashsale-commerce-microservices/actions/workflows/ci.yml)

Platform e-commerce flash sale high-throughput: Go, PostgreSQL, Redis, Redpanda.

## Fitur

- Rate limiter token bucket (per IP dan per user) di API Gateway, dengan Redis tersendiri tanpa persistensi.
- Pemotongan stok atomik dengan Redis Lua, outbox ke Redis Stream.
- Order disimpan asinkron lewat Redpanda; consumer idempoten dengan DLQ.
- Autentikasi JWT (HS256) di gateway; `X-User-ID` dari klien dibuang.
- Saga: simulasi pembayaran, kedaluwarsa otomatis, pengembalian stok.

## Quick start

Butuh Docker dan `make` (di Windows: jalankan lewat WSL, atau panggil perintah `docker compose` di Makefile langsung).

```bash
cp .env.example .env
make up
make migrate
make seed
make load-test
make verify
make test-integration
```

## API

| Method | Path | Keterangan |
|---|---|---|
| POST | `/api/v1/flash-sales/{id}/warmup` | Header `X-Admin-Token` |
| POST | `/api/v1/checkout` | JWT, header `Idempotency-Key`; body `{"flash_sale_id":"...","quantity":1}` |
| GET | `/api/v1/orders/{id}` | JWT |
| POST | `/api/v1/orders/{id}/pay` | JWT; body `{"result":"success"}` atau `"failed"` |

JWT dikirim sebagai `Authorization: Bearer <token>`. Untuk development: `make token SUB=alice`.

Checkout membalas `202`, `409` (habis/sudah beli/batal), atau `429` (rate limit).

## Hasil load test

k6: 5.000 virtual user berebut 100 stok, kedatangan disebar dalam 5 detik. Mesin: Docker 8 CPU, ±3,7 GB memori, k6 di mesin yang sama. Diukur sebelum autentikasi JWT ditambahkan. **Semua putaran menghasilkan tepat 100 order diterima.**

### Pengaruh rate limiter (setelah satu putaran pemanasan)

| Konfigurasi | p95, 3 putaran | Limiter gagal |
|---|---|---|
| Limiter dengan Redis terpisah (dipakai) | 217 / 66 / 38 ms | 0 |
| Limiter berbagi Redis stok | 663 / 158 / 213 ms | 352 / 0 / 54 |
| Limiter dimatikan | 36 / 37 / 153 ms | - |

Saat berbagi Redis, setiap request menambah tulisan AOF. Latency monitor Redis mencatat penulisan ke disk tertahan hingga 7 detik, sehingga limiter melewati batas waktu dan meloloskan request.

### Lonjakan pertama masih belum konsisten

Putaran tanpa pemanasan (sebagian sebelum limiter dipisah) mencatat p95 antara 773 ms dan 5,25 s, di atas target 500 ms. Latensi juga sangat dipengaruhi kondisi mesin dan disk Docker. Angka hangat di atas tidak mewakili lonjakan pertama.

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
  G -.-> RL[(Redis limiter)]
  I -.-> R[(Redis stok)]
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

- Belum ada layanan login: token HS256 dibuat dengan secret bersama dan tidak bisa dicabut sebelum kedaluwarsa. Order Service mempercayai `X-User-ID` dari jaringan internal. Limit per IP masih longgar (2.000 req/detik) agar k6 tidak terblokir.
- Rate limiter bersifat fail-open bila Redis gagal.
- Redis memakai `appendfsync always`. Failover replika bisa kehilangan data; `sold_count` diperbarui asinkron, jadi warm-up ulang setelah kehilangan data masih bisa overselling.
- Relay outbox dan sweeper dirancang untuk satu instance.
- Pengembalian stok tidak instan (sekitar 1–2 detik setelah pembatalan).
- Redis Cluster belum didukung: stream outbox global berada di slot lain.
- Pembayaran hanya simulasi.
