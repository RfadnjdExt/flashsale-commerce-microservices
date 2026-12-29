package http

import (
	"net/http"
	"strings"
)

const userHeader = "X-User-ID"

// Authenticate membuang X-User-ID kiriman klien, lalu mengisinya dari token sah.
// Penolakan dilakukan Require, supaya token sampah tetap terkena rate limit per IP.
func Authenticate(verify func(string) (string, error), next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Del(userHeader)
		if token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
			if sub, err := verify(token); err == nil {
				r.Header.Set(userHeader, sub)
			}
		}
		r.Header.Del("Authorization") // token tidak perlu diteruskan ke service internal
		next.ServeHTTP(w, r)
	})
}

// Require menolak request tanpa identitas terverifikasi.
func Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(userHeader) == "" {
			w.Header().Set("WWW-Authenticate", "Bearer")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"token tidak ada atau tidak valid"}`))
			return
		}
		next.ServeHTTP(w, r)
	})
}
