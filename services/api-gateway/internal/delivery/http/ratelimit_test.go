package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type fake struct {
	ok  bool
	err error
}

func (f fake) Allow(context.Context, string, string) (bool, time.Duration, error) {
	return f.ok, 1500 * time.Millisecond, f.err
}

func TestRateLimit(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(202) })
	run := func(a Allower) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		RateLimit(a, next).ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/checkout", nil))
		return w
	}
	if w := run(fake{ok: false}); w.Code != 429 || w.Header().Get("Retry-After") != "2" {
		t.Fatal(w.Code, w.Header())
	}
	if w := run(fake{ok: true}); w.Code != 202 {
		t.Fatal(w.Code)
	}
	if w := run(fake{err: errors.New("redis mati")}); w.Code != 202 {
		t.Fatal("harus fail-open", w.Code)
	}
}
