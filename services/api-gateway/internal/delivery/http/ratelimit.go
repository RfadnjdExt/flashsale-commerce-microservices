package http

import (
	"context"
	"log/slog"
	"math"
	"net"
	"net/http"
	"strconv"
	"time"
)

type Allower interface {
	Allow(ctx context.Context, ip, userID string) (bool, time.Duration, error)
}

// RateLimit memakai alamat koneksi, bukan X-Forwarded-For yang bisa dipalsukan.
func RateLimit(a Allower, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user := r.Header.Get("X-User-ID")
		if len(user) > 64 {
			http.Error(w, `{"error":"X-User-ID terlalu panjang"}`, http.StatusBadRequest)
			return
		}
		ip, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			ip = r.RemoteAddr
		}
		ctx, cancel := context.WithTimeout(r.Context(), 200*time.Millisecond)
		ok, retry, err := a.Allow(ctx, ip, user)
		cancel()
		switch {
		case err != nil:
			// Fail-open: checkout sendiri tetap butuh Redis, jadi stok aman.
			slog.Warn("rate limiter gagal, request diteruskan", "err", err)
		case !ok:
			w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(retry.Seconds()))))
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"terlalu banyak request"}`))
			return
		}
		next.ServeHTTP(w, r)
	})
}
