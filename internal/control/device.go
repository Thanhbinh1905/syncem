package control

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/policy"
)

const (
	DeviceWindow       = 10 * time.Minute
	DeviceInterval     = 5 * time.Second
	FullDeviceTokenTTL = 30 * 24 * time.Hour
)

var ErrDeviceRate = errors.New("too many device authorization requests")

type DeviceRequest struct {
	Code    string
	Name    string
	Expires time.Time
}

type deviceEntry struct {
	DeviceRequest
	interval   time.Duration
	next       time.Time
	denied     bool
	approvedBy string
	scopes     []policy.Grant
}

type deviceFlow struct {
	codes  map[[32]byte]*deviceEntry
	starts deviceLimit
	polls  deviceLimit
	looks  deviceLimit
}

type deviceLimit struct {
	until time.Time
	total int
	ips   map[string]int
}

func (l *deviceLimit) allow(now time.Time, ip string, perIP, total int) bool {
	if !now.Before(l.until) {
		*l = deviceLimit{until: now.Add(time.Minute), ips: make(map[string]int)}
	}
	if l.total >= total || l.ips[ip] >= perIP {
		return false
	}
	l.total++
	l.ips[ip]++
	return true
}

func (s *Service) StartDevice(name, ip string) (DeviceRequest, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, now := &s.devices, s.now()
	if !d.starts.allow(now, ip, 10, 120) {
		return DeviceRequest{}, "", ErrDeviceRate
	}
	if d.codes == nil {
		d.codes = make(map[[32]byte]*deviceEntry)
	}
	for hash, entry := range d.codes {
		if !now.Before(entry.Expires) {
			delete(d.codes, hash)
		}
	}
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	var userCode [9]byte
	for {
		_, _ = rand.Read(userCode[:])
		for i, b := range userCode {
			userCode[i] = alphabet[int(b)%len(alphabet)]
		}
		userCode[4] = '-'
		unique := true
		for _, entry := range d.codes {
			if entry.Code == string(userCode[:]) {
				unique = false
				break
			}
		}
		if unique {
			break
		}
	}
	var secret [32]byte
	_, _ = rand.Read(secret[:])
	code := base64.RawURLEncoding.EncodeToString(secret[:])
	view := DeviceRequest{Code: string(userCode[:]), Name: truncate(strings.TrimSpace(name), 80), Expires: now.Add(DeviceWindow)}
	d.codes[sha256.Sum256([]byte(code))] = &deviceEntry{DeviceRequest: view, interval: DeviceInterval, next: now.Add(DeviceInterval)}
	return view, code, nil
}

func (s *Service) DeviceRequest(code, ip string) (DeviceRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if !s.devices.looks.allow(now, ip, 30, 300) {
		return DeviceRequest{}, ErrDeviceRate
	}
	e := s.devices.pending(code, now)
	if e == nil {
		return DeviceRequest{}, ErrBadCode
	}
	return e.DeviceRequest, nil
}

func (d *deviceFlow) pending(code string, now time.Time) *deviceEntry {
	code = strings.ReplaceAll(strings.ToUpper(strings.TrimSpace(code)), "-", "")
	if len(code) != 8 {
		return nil
	}
	code = code[:4] + "-" + code[4:]
	for _, e := range d.codes {
		if e.Code == code && now.Before(e.Expires) && !e.denied && e.approvedBy == "" {
			return e
		}
	}
	return nil
}

func (s *Service) DecideDevice(code, browserID, mode, password string, scopes []policy.Grant) error {
	if mode == "full" {
		pol := s.Policy()
		browser, _ := pol.Session(browserID)
		u, _ := pol.User(browser.UserID)
		if verified, err := s.Login(u.Name, password); err != nil || verified.ID != u.ID {
			return ErrBadCredentials
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	e := s.devices.pending(code, now)
	if e == nil {
		return ErrBadCode
	}
	pol := s.Policy()
	browser, ok := pol.Session(browserID)
	if !ok || browser.Kind != policy.KindBrowser || browser.Expires <= now.Unix() {
		return ErrNotFound
	}
	u, ok := pol.User(browser.UserID)
	if !ok || u.Locked {
		return ErrNotFound
	}
	switch mode {
	case "deny":
		e.denied = true
		return nil
	case "full":
		if len(scopes) != 0 {
			return ErrInvalid
		}
	case "scoped":
		if len(scopes) == 0 || len(scopes) > 32 {
			return ErrInvalid
		}
		for i, scope := range scopes {
			folder, ok := policy.ScopePath(strings.TrimSpace(scope.Path))
			if !ok {
				return ErrScopePath
			}
			if scope.Access == "" {
				scope.Access = policy.Read
			}
			scope.Path = folder
			if err := s.validateGrantLocked(scope); err != nil {
				return err
			}
			if !pol.View(u, scope.NodeID, nil).Can(folder, scope.Access == policy.Write) {
				return ErrInvalid
			}
			scopes[i] = scope
		}
	default:
		return ErrInvalid
	}
	e.scopes = scopes
	e.approvedBy = browserID
	return nil
}

type DeviceToken struct {
	Token   string
	Expires int64
	TTL     time.Duration
}

func (s *Service) PollDevice(code, ip string) (DeviceToken, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, now := &s.devices, s.now()
	if !d.polls.allow(now, ip, 120, 3600) {
		return DeviceToken{}, "slow_down", ErrDeviceRate
	}
	hash := sha256.Sum256([]byte(code))
	e, ok := d.codes[hash]
	if !ok || !now.Before(e.Expires) {
		delete(d.codes, hash)
		return DeviceToken{}, "expired_token", nil
	}
	if now.Before(e.next) {
		e.interval += DeviceInterval
		e.next = now.Add(e.interval)
		return DeviceToken{}, "slow_down", nil
	}
	e.next = now.Add(e.interval)
	if e.denied {
		delete(d.codes, hash)
		return DeviceToken{}, "access_denied", nil
	}
	if e.approvedBy == "" {
		return DeviceToken{}, "authorization_pending", nil
	}
	delete(d.codes, hash)
	browser, ok := s.Policy().Session(e.approvedBy)
	if !ok || browser.Expires <= now.Unix() {
		return DeviceToken{}, "access_denied", nil
	}
	ttl := DefaultTokenTTL
	if len(e.scopes) == 0 {
		ttl = FullDeviceTokenTTL
	}
	name := e.Name
	if name == "" {
		name = "CLI"
	}
	tok, session, err := s.newSessionLocked(browser.UserID, policy.KindAPI, name, ttl, e.scopes, ip)
	return DeviceToken{Token: tok, Expires: session.Expires, TTL: ttl}, "", err
}
