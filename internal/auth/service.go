// Package auth handles login: the browser session cookie, CLI bearer tokens and Basic auth.
package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"
)

const (
	CookieName  = "syncem_session"
	SessionTTL  = 12 * time.Hour
	RememberTTL = 30 * 24 * time.Hour
)

var (
	ErrUnauthorized   = errors.New("unauthorized")
	ErrBadCredentials = errors.New("wrong user name or password")
)

// ThrottledError means the client failed too often and must wait.
type ThrottledError struct{ Wait time.Duration }

func (e *ThrottledError) Error() string {
	return fmt.Sprintf("too many failed logins, retry in %ds", int(e.Wait.Seconds())+1)
}

// Service checks credentials and tokens. With an empty user, login is disabled
// and every request is accepted.
type Service struct {
	user, password string
	signer         *Signer
	throttle       *throttle
}

// NewService takes the single account and the server secret. Tokens are signed
// with a key derived from the secret and the credentials, so changing the user
// name or password signs out every browser and revokes every CLI token.
func NewService(user, password string, secret []byte, now func() time.Time) *Service {
	return &Service{
		user:     user,
		password: password,
		signer:   NewSigner(signingKey(secret, user, password), now),
		throttle: newThrottle(now),
	}
}

func signingKey(secret []byte, user, password string) []byte {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte("syncem token key\x00" + user + "\x00" + password))
	return m.Sum(nil)
}

// Enabled reports whether login is required.
func (s *Service) Enabled() bool { return s.user != "" }

// CheckPassword verifies a login attempt from ip, with brute-force throttling.
func (s *Service) CheckPassword(ip, user, password string) error {
	if d := s.throttle.blocked(ip); d > 0 {
		return &ThrottledError{Wait: d}
	}
	userOK := subtle.ConstantTimeCompare([]byte(user), []byte(s.user)) == 1
	passOK := subtle.ConstantTimeCompare([]byte(password), []byte(s.password)) == 1
	if !userOK || !passOK {
		s.throttle.fail(ip)
		return ErrBadCredentials
	}
	s.throttle.reset(ip)
	return nil
}

// Issue signs a token for the account.
func (s *Service) Issue(kind Kind) (string, time.Time) {
	ttl := time.Duration(0)
	switch kind {
	case KindSession:
		ttl = SessionTTL
	case KindRemember:
		ttl = RememberTTL
	}
	return s.signer.Issue(s.user, kind, ttl)
}

// Authenticate accepts the session cookie, a bearer token or Basic credentials.
func (s *Service) Authenticate(r *http.Request) (Token, error) {
	if !s.Enabled() {
		return Token{Kind: KindAPI}, nil
	}
	if h := r.Header.Get("Authorization"); h != "" {
		scheme, value, _ := strings.Cut(h, " ")
		switch strings.ToLower(scheme) {
		case "bearer":
			return s.verify(value)
		case "basic":
			user, pass, ok := r.BasicAuth()
			if !ok {
				return Token{}, ErrUnauthorized
			}
			if err := s.CheckPassword(ClientIP(r), user, pass); err != nil {
				return Token{}, err
			}
			return Token{User: user, Kind: KindAPI}, nil
		}
		return Token{}, ErrUnauthorized
	}
	if ck, err := r.Cookie(CookieName); err == nil {
		return s.verify(ck.Value)
	}
	return Token{}, ErrUnauthorized
}

func (s *Service) verify(raw string) (Token, error) {
	t, err := s.signer.Verify(raw)
	if err != nil || t.User != s.user {
		return Token{}, ErrUnauthorized
	}
	return t, nil
}

// NeedsRenewal reports whether a remembered cookie is past half its lifetime.
func (s *Service) NeedsRenewal(t Token, now time.Time) bool {
	return t.Kind == KindRemember && t.Expires.Sub(now) < RememberTTL/2
}

// ClientIP is the caller's address. X-Forwarded-For is trusted only from loopback,
// where a local proxy such as Tailscale Serve sits.
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			first, _, _ := strings.Cut(xff, ",")
			return strings.TrimSpace(first)
		}
	}
	return host
}

// IsHTTPS reports whether the browser reached us over HTTPS, directly or through a local proxy.
func IsHTTPS(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

type userKey struct{}

// WithUser stores the signed-in user in the context.
func WithUser(ctx context.Context, user string) context.Context {
	return context.WithValue(ctx, userKey{}, user)
}

// UserFrom returns the signed-in user, or "" when login is disabled.
func UserFrom(ctx context.Context) string {
	u, _ := ctx.Value(userKey{}).(string)
	return u
}
