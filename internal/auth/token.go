package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Kind says what a token was issued for.
type Kind string

const (
	KindSession  Kind = "s" // browser cookie, expires when the browser session ends or after SessionTTL
	KindRemember Kind = "r" // browser cookie kept for RememberTTL, renewed while in use
	KindAPI      Kind = "a" // CLI bearer token, never expires; rotate the secret to revoke
)

// Token is a verified token.
type Token struct {
	User    string
	Kind    Kind
	Expires time.Time // zero for API tokens
}

// Signer issues and verifies tokens of the form base64(user|expiry|kind).base64(hmac).
type Signer struct {
	secret []byte
	now    func() time.Time
}

// NewSigner takes the HMAC secret and a clock.
func NewSigner(secret []byte, now func() time.Time) *Signer {
	return &Signer{secret: secret, now: now}
}

// Issue signs a token; ttl 0 means it never expires.
func (s *Signer) Issue(user string, kind Kind, ttl time.Duration) (string, time.Time) {
	var exp time.Time
	var unix int64
	if ttl > 0 {
		exp = s.now().Add(ttl)
		unix = exp.Unix()
	}
	payload := fmt.Sprintf("%s|%d|%s", user, unix, kind)
	return base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." + s.sign(payload), exp
}

// Verify checks the signature and expiry.
func (s *Signer) Verify(token string) (Token, error) {
	enc, sig, ok := strings.Cut(token, ".")
	if !ok {
		return Token{}, ErrUnauthorized
	}
	raw, err := base64.RawURLEncoding.DecodeString(enc)
	if err != nil {
		return Token{}, ErrUnauthorized
	}
	payload := string(raw)
	if !hmac.Equal([]byte(sig), []byte(s.sign(payload))) {
		return Token{}, ErrUnauthorized
	}
	user, rest, _ := strings.Cut(payload, "|")
	expStr, kind, _ := strings.Cut(rest, "|")
	unix, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil {
		return Token{}, ErrUnauthorized
	}
	t := Token{User: user, Kind: Kind(kind)}
	if unix != 0 {
		t.Expires = time.Unix(unix, 0)
		if s.now().After(t.Expires) {
			return Token{}, ErrUnauthorized
		}
	}
	return t, nil
}

func (s *Signer) sign(payload string) string {
	m := hmac.New(sha256.New, s.secret)
	m.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}
