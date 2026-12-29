package domain

import (
	"context"
	"time"
)

// Bucket: isi ulang Rate token per detik, maksimal Burst token.
type Bucket struct {
	Key   string
	Rate  float64
	Burst int
}

// RateLimiter adalah port; implementasi Redis ada di layer repository.
type RateLimiter interface {
	// Allow mengambil satu token dari semua bucket, atau tidak sama sekali.
	Allow(ctx context.Context, buckets ...Bucket) (ok bool, retryAfter time.Duration, err error)
}
