package relay

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/yamux"
)

func selfSigned(t *testing.T, name string) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{name}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pool
}

func waitUp(t *testing.T, tun *Tunnel) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if up, _, _ := tun.Status(); up {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	_, err, _ := tun.Status()
	t.Fatalf("tunnel not up: %s", err)
}

func TestRelayForwardsTLSEndToEnd(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv, err := NewServer(t.TempDir(), l.Addr().String(), log)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = srv.Serve(ctx, l) }()

	// The node: an HTTPS server whose only listener is the tunnel.
	tun, err := NewTunnel(srv.Pairing().Encode(), []string{"files.test"}, strings.Repeat("o", 40), log)
	if err != nil {
		t.Fatal(err)
	}
	defer tun.Close()
	go tun.Run()
	waitUp(t, tun)
	cert, pool := selfSigned(t, "files.test")
	hs := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("hello from the node, you are " + r.RemoteAddr))
	})}
	go func() { _ = hs.Serve(tls.NewListener(tun, &tls.Config{Certificates: []tls.Certificate{cert}})) }()
	defer hs.Close()

	// The client dials the relay but verifies the node's certificate: TLS ends on the node.
	client := &http.Client{Transport: &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: pool, ServerName: "files.test"},
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", l.Addr().String())
		},
	}}
	resp, err := client.Get("https://files.test/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.HasPrefix(string(body), "hello from the node, you are 127.0.0.1:") {
		t.Fatalf("body = %q", body)
	}

	// An unknown name is dropped.
	conn, err := tls.Dial("tcp", l.Addr().String(), &tls.Config{ServerName: "other.test", InsecureSkipVerify: true})
	if err == nil {
		conn.Close()
		t.Fatal("unknown name was answered")
	}

	// Another machine cannot take the name.
	thief, _ := NewTunnel(srv.Pairing().Encode(), []string{"files.test"}, strings.Repeat("x", 40), log)
	defer thief.Close()
	if err := thief.session(); err == nil || !strings.Contains(err.Error(), "belongs to another machine") {
		t.Fatalf("thief: %v", err)
	}

	// A wrong fingerprint is refused before anything is sent.
	p := srv.Pairing()
	p.Fingerprint = strings.Repeat("0", 64)
	fake, _ := NewTunnel(p.Encode(), []string{"files.test"}, strings.Repeat("o", 40), log)
	defer fake.Close()
	if err := fake.session(); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("fake relay: %v", err)
	}
}

func TestPairingCode(t *testing.T) {
	p := Pairing{Addr: "relay.example:443", Fingerprint: "ab", Secret: "s"}
	got, err := ParsePairing(p.Encode())
	if err != nil || got != p {
		t.Fatalf("round trip = %+v, %v", got, err)
	}
	if _, err := ParsePairing("sj1.nope"); err == nil {
		t.Fatal("accepted a join code as a pairing code")
	}
}

func TestRelayTunnelHandshakeWithWaitingClients(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv, err := NewServer(t.TempDir(), l.Addr().String(), log)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = srv.Serve(ctx, l) }()

	dialName := func() {
		raw, err := net.DialTimeout("tcp", l.Addr().String(), time.Second)
		if err != nil {
			return
		}
		defer raw.Close()
		_ = raw.SetDeadline(time.Now().Add(time.Second))
		_ = tls.Client(raw, &tls.Config{ServerName: "files.test", InsecureSkipVerify: true}).Handshake()
	}
	for range 4 {
		go func() {
			for ctx.Err() == nil {
				dialName()
			}
		}()
	}

	for i := range 100 {
		conn, err := tls.Dial("tcp", l.Addr().String(), &tls.Config{ServerName: tunnelServerName, NextProtos: []string{ALPN}, InsecureSkipVerify: true})
		if err != nil {
			t.Fatal(err)
		}
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		if err := writeFrame(conn, hello{Secret: srv.Pairing().Secret, Owner: strings.Repeat("o", 40), Names: []string{"files.test"}}); err != nil {
			t.Fatal(err)
		}
		var rep reply
		if err := readFrame(conn, &rep); err != nil || !rep.OK {
			t.Fatalf("attempt %d: reply %+v, %v", i, rep, err)
		}
		_ = conn.SetDeadline(time.Time{})
		sess, err := yamux.Server(conn, yamuxConfig())
		if err != nil {
			t.Fatal(err)
		}
		raw, err := net.Dial("tcp", l.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		dropped := make(chan error, 1)
		go func() {
			_ = raw.SetDeadline(time.Now().Add(10 * time.Second))
			dropped <- tls.Client(raw, &tls.Config{ServerName: "files.test", InsecureSkipVerify: true}).Handshake()
		}()
		reached := make(chan error, 1)
		go func() {
			for {
				stream, err := sess.Accept()
				if err != nil {
					reached <- err
					return
				}
				line, _ := bufio.NewReader(stream).ReadString('\n')
				if strings.TrimSpace(line) == raw.LocalAddr().String() {
					reached <- nil
					return
				}
				stream.Close()
			}
		}()
		select {
		case err := <-reached:
			if err != nil {
				t.Fatalf("attempt %d: accept: %v", i, err)
			}
		case err := <-dropped:
			t.Fatalf("attempt %d: the relay dropped a client after the node was told OK: %v", i, err)
		case <-time.After(5 * time.Second):
			t.Fatalf("attempt %d: the client never reached the node", i)
		}
		raw.Close()
		sess.Close()
	}
}
