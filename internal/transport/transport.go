// Package transport decides which connections a node accepts: plain HTTP only
// where the link is already encrypted, and HTTPS on a direct TLS port or
// through a relay tunnel, with certificates from an ACME CA.
package transport

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/acme"
	"golang.org/x/crypto/acme/autocert"

	"github.com/Thanhbinh1905/syncem/internal/cluster"
	"github.com/Thanhbinh1905/syncem/internal/control"
	"github.com/Thanhbinh1905/syncem/internal/relay"
	"github.com/Thanhbinh1905/syncem/web"
)

var tailscaleV4 = mustCIDR("100.64.0.0/10")
var tailscaleV6 = mustCIDR("fd7a:115c:a1e0::/48")

func mustCIDR(s string) *net.IPNet {
	_, n, err := net.ParseCIDR(s)
	if err != nil {
		panic(err)
	}
	return n
}

// EncryptedLink reports whether a plain connection to this local address is
// already encrypted: loopback (a local proxy) or an address of the Tailscale
// interface.
func EncryptedLink(local net.Addr) bool {
	host := local.String()
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	return (tailscaleV4.Contains(ip) || tailscaleV6.Contains(ip)) && tunnelAddrs.has(ip)
}

// tunnelAddrs are the addresses of Tailscale's interface. The address range
// alone is not proof: carrier-grade NAT uses 100.64.0.0/10 too.
var tunnelAddrs = &ifaceAddrs{}

type ifaceAddrs struct {
	mu  sync.Mutex
	at  time.Time
	ips map[string]bool
}

func (c *ifaceAddrs) has(ip net.IP) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Since(c.at) > 30*time.Second {
		c.ips, c.at = map[string]bool{}, time.Now()
		ifaces, _ := net.Interfaces()
		for _, i := range ifaces {
			// tailscale0 on Linux and BSD, Tailscale on Windows, utunN on macOS.
			name := strings.ToLower(i.Name)
			if !strings.HasPrefix(name, "tailscale") && !strings.HasPrefix(name, "utun") {
				continue
			}
			addrs, _ := i.Addrs()
			for _, a := range addrs {
				if n, ok := a.(*net.IPNet); ok {
					c.ips[n.IP.String()] = true
				}
			}
		}
	}
	return c.ips[ip.String()]
}

// PlainGuard refuses plain HTTP that arrives on any other address, unless allow is set.
func PlainGuard(allow bool, next http.Handler) http.Handler {
	if allow {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil {
			local, _ := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
			if local != nil && !EncryptedLink(local) {
				w.Header().Set("Content-Type", "text/plain; charset=utf-8")
				w.WriteHeader(http.StatusForbidden)
				if web.LanguageFromRequest(r) == "vi" {
					_, _ = w.Write([]byte("syncem: kết nối HTTP thường không được mã hoá nên bị chặn. Hãy mở bằng địa chỉ HTTPS (tên miền, relay) hoặc qua Tailscale.\n"))
				} else {
					_, _ = w.Write([]byte("syncem: plain HTTP is refused here because it is not encrypted. Use an HTTPS address or Tailscale.\n"))
				}
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// Status is what the Access page shows.
type Status struct {
	TLSAddr      string   `json:"tls_addr,omitempty"`
	TLSError     string   `json:"tls_error,omitempty"`
	RelayUp      bool     `json:"relay_up"`
	RelayError   string   `json:"relay_error,omitempty"`
	Hosts        []string `json:"hosts"`
	Certificates []string `json:"certificates"` // hosts with a certificate on disk
}

// Supervisor runs the TLS listeners for the current access settings.
type Supervisor struct {
	log      *slog.Logger
	srv      *http.Server
	acme     *autocert.Manager
	cacheDir string
	owner    string

	mu       sync.Mutex
	hosts    []string
	ln       net.Listener
	tlsEr    string
	tun      *relay.Tunnel
	relayKey string // the pairing code and host tun was opened with
	addr     string
}

// NewSupervisor prepares TLS for handler. acmeDirectory is the ACME server
// (Let's Encrypt when empty); client is used to reach it.
func NewSupervisor(handler http.Handler, stateDir, acmeDirectory string, client *http.Client, log *slog.Logger) (*Supervisor, error) {
	owner, err := ownerSecret(filepath.Join(stateDir, "relay-owner"))
	if err != nil {
		return nil, err
	}
	s := &Supervisor{log: log, cacheDir: filepath.Join(stateDir, "acme"), owner: owner}
	if acmeDirectory == "" {
		acmeDirectory = autocert.DefaultACMEDirectory
	}
	s.acme = &autocert.Manager{
		Prompt: autocert.AcceptTOS,
		Cache:  autocert.DirCache(s.cacheDir),
		Client: &acme.Client{DirectoryURL: acmeDirectory, HTTPClient: client},
		HostPolicy: func(_ context.Context, host string) error {
			s.mu.Lock()
			defer s.mu.Unlock()
			if slices.Contains(s.hosts, strings.ToLower(host)) {
				return nil
			}
			return errors.New("syncem: no certificate for this name")
		},
	}
	s.srv = &http.Server{
		Handler:           handler,
		TLSConfig:         s.acme.TLSConfig(),
		ReadHeaderTimeout: 15 * time.Second,
		IdleTimeout:       2 * time.Minute,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelDebug),
	}
	return s, nil
}

func ownerSecret(path string) (string, error) {
	if b, err := os.ReadFile(path); err == nil && len(strings.TrimSpace(string(b))) >= 32 {
		return strings.TrimSpace(string(b)), nil
	}
	s := control.NewSecret()
	return s, control.WriteFileAtomic(path, []byte(s+"\n"))
}

// Apply starts the listeners the settings ask for and stops the others.
func (s *Supervisor) Apply(st cluster.Settings) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hosts = st.Hosts()
	if s.ln != nil && s.addr != st.TLSAddr {
		s.ln.Close()
		s.ln, s.addr, s.tlsEr = nil, "", ""
	}
	if st.TLSAddr != "" && st.Domain != "" && s.ln == nil {
		ln, err := net.Listen("tcp", st.TLSAddr)
		if err != nil {
			s.tlsEr = err.Error()
			s.log.Error("cannot open the TLS port", "addr", st.TLSAddr, "err", err)
		} else {
			s.ln, s.addr, s.tlsEr = ln, st.TLSAddr, ""
			go s.serve(tls.NewListener(ln, s.srv.TLSConfig), "tls "+st.TLSAddr)
			s.log.Info("serving HTTPS", "addr", st.TLSAddr, "domain", st.Domain)
		}
	}
	// Keep a tunnel whose pairing is unchanged: closing it would cut off the
	// requests going through it, the save that called Apply among them.
	relayKey := st.RelayCode + "\x00" + st.RelayHost
	if s.tun != nil && s.relayKey == relayKey {
		return
	}
	if s.tun != nil {
		s.tun.Close()
		s.tun = nil
	}
	s.relayKey = relayKey
	if st.RelayCode != "" && st.RelayHost != "" {
		tun, err := relay.NewTunnel(st.RelayCode, []string{st.RelayHost}, s.owner, s.log)
		if err != nil {
			s.log.Error("bad relay pairing code", "err", err)
			return
		}
		s.tun = tun
		go tun.Run()
		go s.serve(tls.NewListener(tun, s.srv.TLSConfig), "relay")
	}
}

func (s *Supervisor) serve(l net.Listener, name string) {
	if err := s.srv.Serve(l); err != nil && !errors.Is(err, net.ErrClosed) && !errors.Is(err, http.ErrServerClosed) {
		s.log.Debug("listener stopped", "listener", name, "err", err)
	}
}

// Status reports the listeners and the relay tunnel.
func (s *Supervisor) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := Status{TLSAddr: s.addr, TLSError: s.tlsEr, Hosts: append([]string{}, s.hosts...), Certificates: []string{}}
	if s.tun != nil {
		st.RelayUp, st.RelayError = s.tun.Status()
	}
	for _, h := range s.hosts {
		if _, err := os.Stat(filepath.Join(s.cacheDir, h)); err == nil {
			st.Certificates = append(st.Certificates, h)
		}
	}
	return st
}

// Close stops every listener.
func (s *Supervisor) Close() {
	s.mu.Lock()
	if s.tun != nil {
		s.tun.Close()
	}
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = s.srv.Shutdown(ctx)
}

// HTTPClient returns a client that also trusts the certificates in caFile,
// for an ACME test server or a private CA.
func HTTPClient(caFile string) (*http.Client, error) {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if caFile != "" {
		pem, err := os.ReadFile(caFile)
		if err != nil {
			return nil, err
		}
		pool, err := x509.SystemCertPool()
		if err != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(pem) {
			return nil, errors.New(caFile + ": no certificate found")
		}
		tr.TLSClientConfig = &tls.Config{RootCAs: pool}
	}
	return &http.Client{Transport: tr}, nil
}
