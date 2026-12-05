// Package relay lets nodes behind NAT be reached through a public machine.
// The relay reads only the server name of each incoming TLS connection and
// pipes the encrypted bytes to the node that claimed that name, over a tunnel
// the node opened. TLS ends on the node, so the relay cannot read the traffic.
package relay

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
)

// ALPN is the protocol a node asks for when it opens its tunnel.
const ALPN = "syncem-tunnel/1"

// tunnelServerName is the SNI a node uses for its tunnel; the relay's
// certificate is pinned by fingerprint, so no public name is needed.
const tunnelServerName = "syncem-relay"

// Pairing is what a node needs to use a relay.
type Pairing struct {
	Addr        string `json:"a"` // host:port of the relay
	Fingerprint string `json:"f"` // SHA-256 of the relay's certificate, hex
	Secret      string `json:"s"`
}

const pairingPrefix = "sr1."

// Encode renders the pairing as one copyable string.
func (p Pairing) Encode() string {
	b, _ := json.Marshal(p)
	return pairingPrefix + base64.RawURLEncoding.EncodeToString(b)
}

// ParsePairing reads a code made by Encode.
func ParsePairing(s string) (Pairing, error) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, pairingPrefix) {
		return Pairing{}, errors.New("not a relay pairing code")
	}
	b, err := base64.RawURLEncoding.DecodeString(s[len(pairingPrefix):])
	var p Pairing
	if err != nil || json.Unmarshal(b, &p) != nil || p.Addr == "" || p.Fingerprint == "" || p.Secret == "" {
		return Pairing{}, errors.New("the relay pairing code is damaged")
	}
	return p, nil
}

// Fingerprint is the hex SHA-256 of a certificate.
func Fingerprint(cert *x509.Certificate) string {
	sum := sha256.Sum256(cert.Raw)
	return hex.EncodeToString(sum[:])
}

// hello is the node's first message on a tunnel.
type hello struct {
	Secret string   `json:"secret"`
	Owner  string   `json:"owner"` // a node-held secret; the relay keeps its hash per claimed name
	Names  []string `json:"names"`
}

type reply struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

// writeFrame writes a length-prefixed JSON message.
func writeFrame(w io.Writer, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(b)))
	_, err = w.Write(append(hdr[:], b...))
	return err
}

// readFrame reads a message written by writeFrame, without reading past it.
func readFrame(r io.Reader, v any) error {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return err
	}
	n := binary.BigEndian.Uint32(hdr[:])
	if n > 64<<10 {
		return errors.New("frame too large")
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// peekHello reads a TLS ClientHello without answering it, and returns it with
// the bytes read so far, to be replayed to whoever ends the handshake.
func peekHello(conn net.Conn) (*tls.ClientHelloInfo, []byte, error) {
	var buf bytes.Buffer
	var info *tls.ClientHelloInfo
	errDone := errors.New("done")
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	defer conn.SetReadDeadline(time.Time{})
	err := tls.Server(readOnly{r: io.TeeReader(conn, &buf)}, &tls.Config{
		GetConfigForClient: func(h *tls.ClientHelloInfo) (*tls.Config, error) {
			info = &tls.ClientHelloInfo{ServerName: strings.ToLower(h.ServerName), SupportedProtos: append([]string(nil), h.SupportedProtos...)}
			return nil, errDone
		},
	}).Handshake()
	if info == nil {
		return nil, nil, fmt.Errorf("no TLS client hello: %w", err)
	}
	return info, buf.Bytes(), nil
}

// readOnly is a net.Conn that can only be read; the handshake probe never writes.
type readOnly struct{ r io.Reader }

func (c readOnly) Read(p []byte) (int, error)     { return c.r.Read(p) }
func (readOnly) Write([]byte) (int, error)        { return 0, io.ErrClosedPipe }
func (readOnly) Close() error                     { return nil }
func (readOnly) LocalAddr() net.Addr              { return nil }
func (readOnly) RemoteAddr() net.Addr             { return nil }
func (readOnly) SetDeadline(time.Time) error      { return nil }
func (readOnly) SetReadDeadline(time.Time) error  { return nil }
func (readOnly) SetWriteDeadline(time.Time) error { return nil }

// prefixConn replays bytes already read before reading on.
type prefixConn struct {
	net.Conn
	prefix []byte
}

func (c *prefixConn) Read(p []byte) (int, error) {
	if len(c.prefix) > 0 {
		n := copy(p, c.prefix)
		c.prefix = c.prefix[n:]
		return n, nil
	}
	return c.Conn.Read(p)
}

// pipe copies both ways and closes both ends when either side finishes.
func pipe(a, b net.Conn) {
	done := make(chan struct{}, 2)
	cp := func(dst, src net.Conn) {
		_, _ = io.Copy(dst, src)
		done <- struct{}{}
	}
	go cp(a, b)
	go cp(b, a)
	<-done
	a.Close()
	b.Close()
	<-done
}
