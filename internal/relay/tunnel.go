package relay

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/hashicorp/yamux"
)

// Tunnel is a node's connection to a relay. It is a net.Listener: every client
// connection the relay forwards comes out of Accept, with the client's address
// as its remote address.
type Tunnel struct {
	pairing Pairing
	names   []string
	owner   string
	log     *slog.Logger

	conns  chan net.Conn
	ctx    context.Context
	cancel context.CancelFunc

	mu        sync.Mutex
	connected bool
	lastErr   string
	downSince time.Time
}

// NewTunnel prepares a tunnel; Run connects it. owner is a secret this node
// keeps, so only it can claim its names again.
func NewTunnel(code string, names []string, owner string, log *slog.Logger) (*Tunnel, error) {
	p, err := ParsePairing(code)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Tunnel{pairing: p, names: names, owner: owner, log: log, conns: make(chan net.Conn), ctx: ctx, cancel: cancel}, nil
}

// Status reports whether the tunnel is up, its last error, and when the failure started.
func (t *Tunnel) Status() (bool, string, time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.connected, t.lastErr, t.downSince
}

func (t *Tunnel) setStatus(up bool, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.connected = up
	if up {
		t.lastErr, t.downSince = "", time.Time{}
	} else if err != nil {
		t.lastErr = err.Error()
		if t.downSince.IsZero() {
			t.downSince = time.Now()
		}
	}
}

// Run keeps the tunnel connected until Close.
func (t *Tunnel) Run() {
	backoff := time.Second
	for t.ctx.Err() == nil {
		start := time.Now()
		err := t.session()
		t.setStatus(false, err)
		if t.ctx.Err() != nil {
			return
		}
		if time.Since(start) > time.Minute {
			backoff = time.Second
		}
		t.log.Warn("relay tunnel down", "relay", t.pairing.Addr, "err", err, "retry", backoff)
		select {
		case <-t.ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 30*time.Second)
	}
}

func (t *Tunnel) session() error {
	d := &tls.Dialer{
		NetDialer: &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second},
		Config: &tls.Config{
			ServerName:         tunnelServerName,
			NextProtos:         []string{ALPN},
			MinVersion:         tls.VersionTLS13,
			InsecureSkipVerify: true, // replaced by the fingerprint check below
			VerifyConnection: func(cs tls.ConnectionState) error {
				if len(cs.PeerCertificates) == 0 || Fingerprint(cs.PeerCertificates[0]) != t.pairing.Fingerprint {
					return errors.New("the relay's certificate does not match the pairing code")
				}
				return nil
			},
		},
	}
	conn, err := d.DialContext(t.ctx, "tcp", t.pairing.Addr)
	if err != nil {
		return err
	}
	stop := context.AfterFunc(t.ctx, func() { conn.Close() })
	defer stop()
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	if err := writeFrame(conn, hello{Secret: t.pairing.Secret, Owner: t.owner, Names: t.names}); err != nil {
		conn.Close()
		return err
	}
	var rep reply
	if err := readFrame(conn, &rep); err != nil {
		conn.Close()
		return fmt.Errorf("relay hello: %w", err)
	}
	if !rep.OK {
		conn.Close()
		return fmt.Errorf("relay refused: %s", rep.Error)
	}
	_ = conn.SetDeadline(time.Time{})
	sess, err := yamux.Server(conn, yamuxConfig())
	if err != nil {
		conn.Close()
		return err
	}
	defer sess.Close()
	t.setStatus(true, nil)
	t.log.Info("relay tunnel up", "relay", t.pairing.Addr, "names", strings.Join(t.names, ","))
	for {
		stream, err := sess.Accept()
		if err != nil {
			return err
		}
		go t.deliver(stream)
	}
}

// deliver reads the client address line and hands the stream to Accept.
func (t *Tunnel) deliver(stream net.Conn) {
	_ = stream.SetReadDeadline(time.Now().Add(10 * time.Second))
	var line []byte
	b := make([]byte, 1)
	for len(line) < 128 {
		if _, err := stream.Read(b); err != nil {
			stream.Close()
			return
		}
		if b[0] == '\n' {
			break
		}
		line = append(line, b[0])
	}
	_ = stream.SetReadDeadline(time.Time{})
	remote, err := net.ResolveTCPAddr("tcp", string(line))
	if err != nil {
		stream.Close()
		return
	}
	select {
	case t.conns <- &clientConn{Conn: stream, remote: remote}:
	case <-t.ctx.Done():
		stream.Close()
	}
}

type clientConn struct {
	net.Conn
	remote net.Addr
}

func (c *clientConn) RemoteAddr() net.Addr { return c.remote }

// Accept returns the next forwarded client connection.
func (t *Tunnel) Accept() (net.Conn, error) {
	select {
	case c := <-t.conns:
		return c, nil
	case <-t.ctx.Done():
		return nil, net.ErrClosed
	}
}

// Close stops the tunnel.
func (t *Tunnel) Close() error {
	t.cancel()
	return nil
}

// Addr names the relay.
func (t *Tunnel) Addr() net.Addr { return relayAddr(t.pairing.Addr) }

type relayAddr string

func (a relayAddr) Network() string { return "relay" }
func (a relayAddr) String() string  { return string(a) }
