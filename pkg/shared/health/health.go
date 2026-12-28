// Package health menyediakan handler /health.
// Tahap inisiasi: cek dependensi hanya sebatas koneksi TCP.
package health

import (
	"encoding/json"
	"net"
	"net/http"
	"time"
)

func Handler(service string, deps map[string]string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		status, code := "ok", http.StatusOK
		checks := make(map[string]string, len(deps))
		for name, addr := range deps {
			conn, err := net.DialTimeout("tcp", addr, 500*time.Millisecond)
			if err != nil {
				checks[name], status, code = "down", "degraded", http.StatusServiceUnavailable
				continue
			}
			_ = conn.Close()
			checks[name] = "up"
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]any{"service": service, "status": status, "checks": checks})
	}
}
