package http

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAuthIgnoresClientUserID(t *testing.T) {
	var got string
	h := Authenticate(func(token string) (string, error) {
		if token == "sah" {
			return "alice", nil
		}
		return "", errors.New("ditolak")
	}, Require(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = r.Header.Get("X-User-ID") })))

	for auth, want := range map[string]int{"": 401, "Bearer palsu": 401, "Bearer sah": 200} {
		got = ""
		r := httptest.NewRequest("POST", "/api/v1/checkout", nil)
		r.Header.Set("X-User-ID", "korban")
		r.Header.Set("Authorization", auth)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want || (want == 200 && got != "alice") {
			t.Error(auth, w.Code, got)
		}
	}
}
