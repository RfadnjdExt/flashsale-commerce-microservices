package usecase

import (
	"strings"
	"testing"
	"time"
)

func TestVerify(t *testing.T) {
	secret, now := []byte("rahasia-untuk-test-minimal-32-byte!!"), time.Now()
	good := Sign(secret, "alice", now.Add(time.Minute))
	if sub, err := Verify(secret, good, now); err != nil || sub != "alice" {
		t.Fatal(sub, err)
	}
	p := strings.Split(good, ".")
	other := strings.Split(Sign(secret, "bob", now.Add(time.Minute)), ".")
	none := b64.EncodeToString([]byte(`{"alg":"none"}`))
	signed := func(header, body string) string {
		return header + "." + body + "." + b64.EncodeToString(mac(secret, header+"."+body))
	}
	bad := map[string]string{
		"kedaluwarsa":   Sign(secret, "alice", now.Add(-time.Second)),
		"tanpa sub":     Sign(secret, "", now.Add(time.Minute)),
		"secret lain":   Sign([]byte("secret-lain"), "alice", now.Add(time.Minute)),
		"payload ganti": p[0] + "." + other[1] + "." + p[2],
		"alg none":      none + "." + p[1] + ".",
		"alg palsu":     signed(none, p[1]),
		"tanpa exp":     signed(p[0], b64.EncodeToString([]byte(`{"sub":"alice"}`))),
		"sampah":        "abc",
	}
	for name, token := range bad {
		if _, err := Verify(secret, token, now); err == nil {
			t.Error(name, "seharusnya ditolak")
		}
	}
}
