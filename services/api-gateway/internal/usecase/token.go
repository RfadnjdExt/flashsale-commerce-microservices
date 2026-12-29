package usecase

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

var ErrInvalidToken = errors.New("token tidak valid")

var b64 = base64.RawURLEncoding

type claims struct {
	Sub string `json:"sub"`
	Exp int64  `json:"exp"`
	Nbf int64  `json:"nbf,omitempty"`
}

func mac(secret []byte, data string) []byte {
	h := hmac.New(sha256.New, secret)
	h.Write([]byte(data))
	return h.Sum(nil)
}

// Sign membuat JWT HS256. Dipakai CLI dan test; gateway tidak menerbitkan token.
func Sign(secret []byte, sub string, exp time.Time) string {
	body, _ := json.Marshal(claims{Sub: sub, Exp: exp.Unix()})
	data := b64.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`)) + "." + b64.EncodeToString(body)
	return data + "." + b64.EncodeToString(mac(secret, data))
}

// Verify hanya menerima HS256, apa pun yang diklaim token.
func Verify(secret []byte, token string, now time.Time) (string, error) {
	p := strings.Split(token, ".")
	if len(p) != 3 {
		return "", ErrInvalidToken
	}
	sig, err := b64.DecodeString(p[2])
	if err != nil || !hmac.Equal(sig, mac(secret, p[0]+"."+p[1])) {
		return "", ErrInvalidToken
	}
	var header struct {
		Alg string `json:"alg"`
	}
	var c claims
	if decode(p[0], &header) != nil || header.Alg != "HS256" || decode(p[1], &c) != nil {
		return "", ErrInvalidToken
	}
	if c.Sub == "" || len(c.Sub) > 64 || now.Unix() >= c.Exp || now.Unix() < c.Nbf {
		return "", ErrInvalidToken
	}
	return c.Sub, nil
}

func decode(part string, v any) error {
	raw, err := b64.DecodeString(part)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}
