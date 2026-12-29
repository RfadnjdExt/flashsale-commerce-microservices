package redisstore

import (
	"context"
	_ "embed"
	"time"

	"github.com/redis/go-redis/v9"

	"flashsale/services/api-gateway/internal/domain"
)

//go:embed bucket.lua
var src string

var script = redis.NewScript(src)

type Limiter struct{ RDB *redis.Client }

func (l Limiter) Allow(ctx context.Context, buckets ...domain.Bucket) (bool, time.Duration, error) {
	keys := make([]string, len(buckets))
	args := make([]any, 0, 2*len(buckets))
	for i, b := range buckets {
		keys[i] = b.Key
		args = append(args, b.Rate, b.Burst)
	}
	ms, err := script.Run(ctx, l.RDB, keys, args...).Int64()
	if err != nil {
		return false, 0, err
	}
	return ms == 0, time.Duration(ms) * time.Millisecond, nil
}
