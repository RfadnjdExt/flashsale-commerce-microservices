package usecase

import (
	"context"
	"time"

	"flashsale/services/api-gateway/internal/domain"
)

// Limit membatasi per IP dan, bila ada, per user.
type Limit struct {
	Limiter  domain.RateLimiter
	IP, User domain.Bucket // Key diisi per request
}

func (l Limit) Allow(ctx context.Context, ip, userID string) (bool, time.Duration, error) {
	b := l.IP
	b.Key = "rl:ip:" + ip
	buckets := []domain.Bucket{b}
	if userID != "" {
		u := l.User
		u.Key = "rl:user:" + userID
		buckets = append(buckets, u)
	}
	return l.Limiter.Allow(ctx, buckets...)
}
