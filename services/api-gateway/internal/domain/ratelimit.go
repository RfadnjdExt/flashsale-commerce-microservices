package domain

import "context"

// RateLimiter adalah port; implementasi Redis ada di layer repository.
type RateLimiter interface {
	Allow(ctx context.Context, key string) (bool, error)
}
