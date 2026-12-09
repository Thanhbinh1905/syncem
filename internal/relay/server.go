package relay

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/hashicorp/yamux"

	"github.com/Thanhbinh1905/syncem/internal/control"
)

// Server is the relay: it accepts tunnels from nodes and forwards client
// connections to them by server name.
type Server struct {
	log      *slog.Logger
	stateDir string
	cert     tls.Certificate
	secret   string
	pairing  Pairing

	mu       sync.Mutex
	claims   map[string]string // name -> owner hash
	sessions map[string]*tunnelRoute
}

// tunnelRoute points names at a tunnel. The relay registers it before telling
// the node OK; ready closes once the tunnel's session is set or the handshake
// failed, so a client that arrives in between waits instead of being dropped.
type tunnelRoute struct {
	ready   chan struct{}
	mu      sync.Mutex
	settled bool
	session *yamux.Session
}

func newTunnelRoute() *tunnelRoute {
	return &tunnelRoute{ready: make(chan struct{})}
}

func (r *tunnelRoute) settle(session *yamux.Session) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.settled {
		return false
	}
	r.settled = true
	r.session = session
	close(r.ready)
	return true
}

func (r *tunnelRoute) active() *yamux.Session {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.session
}

// NewServer loads or creates the relay's certificate, secret and claims.
// publicAddr is the host:port nodes dial, written into the pairing code.
func NewServer(stateDir, publicAddr string, log *slog.Logger) (*Server, error) {
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return nil, err
	}
	cert, err := loadOrCreateCert(filepath.Join(stateDir, "relay-cert.pem"), filepath.Join(stateDir, "relay-key.pem"))
	if err != nil {
		return nil, fmt.Errorf("relay certificate: %w", err)
	}
	secretPath := filepath.Join(stateDir, "relay-secret")
	secret := ""
	if b, err := os.ReadFile(secretPath); err == nil {
		secret = strings.TrimSpace(string(b))
	}
	if len(secret) < 32 {
		secret = control.NewSecret()
		if err := control.WriteFileAtomic(secretPath, []byte(secret+"\n")); err != nil {
			return nil, err
		}
	}
	s := &Server{log: log, stateDir: stateDir, cert: cert, secret: secret, claims: map[string]string{}, sessions: map[string]*tunnelRoute{}}
	if b, err := os.ReadFile(s.claimsPath()); err == nil {
		if err := json.Unmarshal(b, &s.claims); err != nil {
			return nil, fmt.Errorf("parse claims: %w", err)
		}
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return nil, err
	}
	s.pairing = Pairing{Addr: publicAddr, Fingerprint: Fingerprint(leaf), Secret: secret}
	return s, nil
}

// Pairing is the code nodes paste on their Access page.
func (s *Server) Pairing() Pairing { return s.pairing }

func (s *Server) claimsPath() string { return filepath.Join(s.stateDir, "relay-claims.json") }

// Serve accepts connections on l until ctx ends.
func (s *Server) Serve(ctx context.Context, l net.Listener) error {
	go func() {
		<-ctx.Done()
		l.Close()
	}()
	for {
		conn, err := l.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				time.Sleep(50 * time.Millisecond)
				continue
			}
			return err
		}
		go s.handle(conn)
	}
}

func (s *Server) handle(conn net.Conn) {
	info, prefix, err := peekHello(conn)
	if err != nil {
		conn.Close()
		return
	}
	pc := &prefixConn{Conn: conn, prefix: prefix}
	for _, p := range info.SupportedProtos {
		if p == ALPN {
			s.tunnel(pc)
			return
		}
	}
	s.forward(pc, info.ServerName)
}

// forward pipes a client connection to the node that claimed its server name.
func (s *Server) forward(conn net.Conn, name string) {
	s.mu.Lock()
	route := s.sessions[name]
	s.mu.Unlock()
	if route == nil {
		s.log.Debug("no node for name", "name", name, "ip", conn.RemoteAddr())
		conn.Close()
		return
	}
	<-route.ready
	sess := route.active()
	if sess == nil {
		conn.Close()
		return
	}
	stream, err := sess.Open()
	if err != nil {
		conn.Close()
		return
	}
	if _, err := stream.Write([]byte(conn.RemoteAddr().String() + "\n")); err != nil {
		stream.Close()
		conn.Close()
		return
	}
	pipe(conn, stream)
}

var hostPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)

// tunnel ends TLS with the relay's own certificate, checks the node's hello
// and keeps the multiplexed session for its names.
func (s *Server) tunnel(raw net.Conn) {
	tc := tls.Server(raw, &tls.Config{Certificates: []tls.Certificate{s.cert}, NextProtos: []string{ALPN}, MinVersion: tls.VersionTLS13})
	_ = tc.SetDeadline(time.Now().Add(15 * time.Second))
	var h hello
	if err := tc.Handshake(); err != nil {
		raw.Close()
		return
	}
	if err := readFrame(tc, &h); err != nil {
		tc.Close()
		return
	}
	fail := func(msg string) {
		_ = writeFrame(tc, reply{Error: msg})
		tc.Close()
	}
	if subtle.ConstantTimeCompare([]byte(h.Secret), []byte(s.secret)) != 1 {
		s.log.Warn("tunnel refused: wrong secret", "ip", raw.RemoteAddr())
		fail("wrong relay secret")
		return
	}
	if len(h.Owner) < 32 || len(h.Names) == 0 || len(h.Names) > 8 {
		fail("bad hello")
		return
	}
	owner := hashOwner(h.Owner)
	s.mu.Lock()
	for i, n := range h.Names {
		n = strings.ToLower(strings.TrimSpace(n))
		h.Names[i] = n
		if !hostPattern.MatchString(n) {
			s.mu.Unlock()
			fail("not a host name: " + n)
			return
		}
		if o, ok := s.claims[n]; ok && o != owner {
			s.mu.Unlock()
			fail("the name " + n + " belongs to another machine")
			return
		}
	}
	var added []string
	for _, n := range h.Names {
		if _, ok := s.claims[n]; !ok {
			s.claims[n] = owner
			added = append(added, n)
		}
	}
	if len(added) > 0 {
		// Saved under the lock, so snapshots land in order; a claim that cannot be
		// kept across a restart is not granted.
		claims, _ := json.MarshalIndent(s.claims, "", "  ")
		if err := control.WriteFileAtomic(s.claimsPath(), claims); err != nil {
			for _, n := range added {
				delete(s.claims, n)
			}
			s.mu.Unlock()
			s.log.Error("cannot save claims", "err", err)
			fail("the relay cannot save its state")
			return
		}
	}
	route := newTunnelRoute()
	var oldRoutes []*tunnelRoute
	for _, n := range h.Names {
		if old := s.sessions[n]; old != nil && old != route {
			oldRoutes = append(oldRoutes, old)
		}
		s.sessions[n] = route
	}
	s.mu.Unlock()
	for _, old := range oldRoutes {
		old.settle(nil)
		if oldSession := old.active(); oldSession != nil {
			oldSession.Close()
		}
	}
	if err := writeFrame(tc, reply{OK: true}); err != nil {
		s.removeRoute(h.Names, route)
		route.settle(nil)
		tc.Close()
		return
	}
	_ = tc.SetDeadline(time.Time{})
	sess, err := yamux.Client(tc, yamuxConfig())
	if err != nil {
		s.removeRoute(h.Names, route)
		route.settle(nil)
		tc.Close()
		return
	}
	if !route.settle(sess) {
		s.removeRoute(h.Names, route)
		sess.Close()
		return
	}
	s.log.Info("node connected", "names", strings.Join(h.Names, ","), "ip", raw.RemoteAddr())
	<-sess.CloseChan()
	s.removeRoute(h.Names, route)
	s.log.Info("node disconnected", "names", strings.Join(h.Names, ","))
}

func (s *Server) removeRoute(names []string, route *tunnelRoute) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, n := range names {
		if s.sessions[n] == route {
			delete(s.sessions, n)
		}
	}
}

func hashOwner(o string) string {
	sum := sha256.Sum256([]byte(o))
	return hex.EncodeToString(sum[:])
}

func yamuxConfig() *yamux.Config {
	c := yamux.DefaultConfig()
	c.LogOutput = nil
	c.Logger = nopLogger{}
	c.KeepAliveInterval = 20 * time.Second
	c.MaxStreamWindowSize = 4 << 20
	return c
}

type nopLogger struct{}

func (nopLogger) Print(...any)          {}
func (nopLogger) Printf(string, ...any) {}
func (nopLogger) Println(...any)        {}

func loadOrCreateCert(certPath, keyPath string) (tls.Certificate, error) {
	if c, err := tls.LoadX509KeyPair(certPath, keyPath); err == nil {
		return c, nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	serial, _ := rand.Int(rand.Reader, big.NewInt(1<<62))
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: tunnelServerName},
		DNSNames:     []string{tunnelServerName},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().AddDate(20, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, err
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return tls.Certificate{}, err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	if err := control.WriteFileAtomic(keyPath, keyPEM); err != nil {
		return tls.Certificate{}, err
	}
	if err := control.WriteFileAtomic(certPath, certPEM); err != nil {
		return tls.Certificate{}, err
	}
	return tls.X509KeyPair(certPEM, keyPEM)
}
