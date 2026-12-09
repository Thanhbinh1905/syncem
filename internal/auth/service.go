// Package auth signs people in and checks every request against the policy:
// session cookies, bearer tokens and Basic credentials.
package auth

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/control"
	"github.com/Thanhbinh1905/syncem/internal/policy"
	"github.com/Thanhbinh1905/syncem/internal/token"
)

const (
	CookieName  = "syncem_session"
	SessionTTL  = 12 * time.Hour
	RememberTTL = 30 * 24 * time.Hour
)

var (
	ErrUnauthorized      = errors.New("unauthorized")
	ErrBadCredentials    = control.ErrBadCredentials
	ErrForbidden         = errors.New("forbidden")
	ErrPolicyUnavailable = errors.New("session policy unavailable; try again shortly")
)

// ThrottledError means the client failed too often and must wait.
type ThrottledError struct{ Wait time.Duration }

func (e *ThrottledError) Error() string {
	return fmt.Sprintf("too many failed attempts, retry in %ds", int(e.Wait.Seconds())+1)
}

// Source is the policy a node enforces: the control's own on the control, the
// cached copy on a member.
type Source interface {
	Policy() *policy.Policy
	NodeID() string
}

// Principal is a signed-in request.
type Principal struct {
	User    policy.User
	Session policy.Session
	View    policy.View
	Token   string // the token that authenticated the request, "" for Basic with a password
	Cookie  bool   // the token came from the session cookie
}

// Admin reports whether the user is an admin with an unscoped session.
func (p *Principal) Admin() bool { return p.User.Role == policy.RoleAdmin && !p.Session.Scoped() }

// Authenticator checks credentials. ctrl is nil on a member node, which cannot check passwords.
type Authenticator struct {
	src              Source
	ctrl             *control.Service
	throttle         *throttle
	now              func() time.Time
	policyForVersion func(context.Context, int64) (*policy.Policy, error)
}

// NewAuthenticator wires the local policy and, on members, a way to read it from the control.
func NewAuthenticator(src Source, ctrl *control.Service, now func() time.Time, policyForVersion func(context.Context, int64) (*policy.Policy, error)) *Authenticator {
	return &Authenticator{src: src, ctrl: ctrl, throttle: newThrottle(now), now: now, policyForVersion: policyForVersion}
}

// Control is the control service, or nil on a member node.
func (a *Authenticator) Control() *control.Service { return a.ctrl }

// Policy is the policy in force.
func (a *Authenticator) Policy() *policy.Policy { return a.src.Policy() }

// NodeID is this node's ID.
func (a *Authenticator) NodeID() string { return a.src.NodeID() }

// FromToken checks a token against the policy.
func (a *Authenticator) FromToken(ctx context.Context, tok string) (*Principal, error) {
	p := a.src.Policy()
	c, err := token.Verify(p.ControlKey, tok)
	if err != nil || c.Cluster != p.ClusterID {
		return nil, ErrUnauthorized
	}
	if c.Expires != 0 && a.now().Unix() > c.Expires {
		return nil, ErrUnauthorized
	}
	sess, ok := p.Session(c.Session)
	if !ok && c.PolicyVersion > p.Version && a.policyForVersion != nil {
		p, err = a.policyForVersion(ctx, c.PolicyVersion)
		if err != nil {
			return nil, err
		}
		if c.Expires != 0 && a.now().Unix() > c.Expires {
			return nil, ErrUnauthorized
		}
		sess, ok = p.Session(c.Session)
	}
	if !ok || sess.UserID != c.User || (sess.Expires != 0 && a.now().Unix() > sess.Expires) {
		return nil, ErrUnauthorized
	}
	u, ok := p.User(c.User)
	if !ok || u.Locked {
		return nil, ErrUnauthorized
	}
	return &Principal{User: u, Session: sess, View: p.View(u, a.src.NodeID(), sess.AccessScopes()), Token: tok}, nil
}

// Authenticate accepts the session cookie, a bearer token or Basic credentials.
// With Basic, the password is an API token or, on the control, the account password.
func (a *Authenticator) Authenticate(r *http.Request) (*Principal, error) {
	ip := ClientIP(r)
	if h := r.Header.Get("Authorization"); h != "" {
		scheme, value, _ := strings.Cut(h, " ")
		switch strings.ToLower(scheme) {
		case "bearer":
			return a.touch(a.FromToken(r.Context(), strings.TrimSpace(value)))(ip)
		case "basic":
			user, pass, ok := r.BasicAuth()
			if !ok {
				return nil, ErrUnauthorized
			}
			return a.basic(r.Context(), ip, user, pass)
		}
		return nil, ErrUnauthorized
	}
	if ck, err := r.Cookie(CookieName); err == nil {
		p, err := a.FromToken(r.Context(), ck.Value)
		if err == nil {
			p.Cookie = true
		}
		return a.touch(p, err)(ip)
	}
	return nil, ErrUnauthorized
}

func (a *Authenticator) touch(p *Principal, err error) func(ip string) (*Principal, error) {
	return func(ip string) (*Principal, error) {
		if err == nil && a.ctrl != nil {
			a.ctrl.Touch(p.Session.ID, ip)
		}
		return p, err
	}
}

func (a *Authenticator) basic(ctx context.Context, ip, user, pass string) (*Principal, error) {
	if d := a.throttle.blocked(ip); d > 0 {
		return nil, &ThrottledError{Wait: d}
	}
	if strings.HasPrefix(pass, "v2.") {
		p, err := a.FromToken(ctx, pass)
		if errors.Is(err, ErrPolicyUnavailable) {
			return nil, err
		}
		if err == nil && strings.EqualFold(p.User.Name, strings.TrimSpace(user)) {
			a.throttle.reset(ip)
			return a.touch(p, nil)(ip)
		}
	} else if a.ctrl != nil {
		u, err := a.ctrl.Login(user, pass)
		if err == nil {
			a.throttle.reset(ip)
			pol := a.src.Policy()
			return &Principal{User: u, Session: policy.Session{ID: "basic", UserID: u.ID, Kind: policy.KindAPI},
				View: pol.View(u, a.src.NodeID(), nil)}, nil
		}
	}
	a.throttle.fail(ip)
	return nil, ErrUnauthorized
}

// CheckPassword verifies a login on the control, with brute-force throttling.
func (a *Authenticator) CheckPassword(ip, user, password string) (policy.User, error) {
	if d := a.throttle.blocked(ip); d > 0 {
		return policy.User{}, &ThrottledError{Wait: d}
	}
	u, err := a.ctrl.Login(user, password)
	if err != nil {
		a.throttle.fail(ip)
		return policy.User{}, err
	}
	a.throttle.reset(ip)
	return u, nil
}

// Throttle runs fn unless ip is locked out, and counts a failure when fn fails
// with one of the errors in counted.
func (a *Authenticator) Throttle(ip string, fn func() error, counted ...error) error {
	if d := a.throttle.blocked(ip); d > 0 {
		return &ThrottledError{Wait: d}
	}
	err := fn()
	for _, c := range counted {
		if errors.Is(err, c) {
			a.throttle.fail(ip)
			return err
		}
	}
	if err == nil {
		a.throttle.reset(ip)
	}
	return err
}

// ClientIP is the caller's address. X-Forwarded-For is trusted only from loopback,
// where a local proxy such as Tailscale Serve sits, and only its last hop: the one
// that proxy appended. The client controls the hops before it.
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		if xff := r.Header.Values("X-Forwarded-For"); len(xff) > 0 {
			hops := strings.Split(xff[len(xff)-1], ",")
			if last := strings.TrimSpace(hops[len(hops)-1]); last != "" {
				return last
			}
		}
	}
	return host
}

// IsHTTPS reports whether the browser reached us over HTTPS, directly or through a local proxy.
func IsHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback() && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

// Origin is the scheme and host the browser used for this request.
func Origin(r *http.Request) string {
	scheme := "http"
	if IsHTTPS(r) {
		scheme = "https"
	}
	host := r.Host
	if h := r.Header.Get("X-Forwarded-Host"); h != "" && r.TLS == nil {
		if ip := net.ParseIP(hostOnly(r.RemoteAddr)); ip != nil && ip.IsLoopback() {
			host = h
		}
	}
	return scheme + "://" + host
}

func hostOnly(hostport string) string {
	h, _, err := net.SplitHostPort(hostport)
	if err != nil {
		return hostport
	}
	return h
}

type principalKey struct{}

// WithPrincipal stores the signed-in principal in the context.
func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

// PrincipalFrom returns the signed-in principal, or nil.
func PrincipalFrom(ctx context.Context) *Principal {
	p, _ := ctx.Value(principalKey{}).(*Principal)
	return p
}
