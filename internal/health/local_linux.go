package health

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	"golang.org/x/sys/unix"
)

func socket(pid int) string { return "@syncem-health-" + strconv.Itoa(pid) }

func StartLocal(version string, log *slog.Logger) func() {
	l, err := net.Listen("unix", socket(os.Getpid()))
	if err != nil {
		log.Warn("cannot serve local update health check", "err", err)
		return func() {}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", Handler(version))
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 2 * time.Second, WriteTimeout: 2 * time.Second, MaxHeaderBytes: 4096}
	srv.SetKeepAlivesEnabled(false)
	go func() { _ = srv.Serve(l) }()
	return func() {
		_ = l.Close()
		_ = srv.Close()
	}
}

func Check(ctx context.Context, pid int, version string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://localhost/healthz", nil)
	if err != nil {
		return err
	}
	transport := &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var dial net.Dialer
		conn, err := dial.DialContext(ctx, "unix", socket(pid))
		if err != nil {
			return nil, err
		}
		if err := checkPeer(conn.(*net.UnixConn), pid); err != nil {
			_ = conn.Close()
			return nil, err
		}
		return conn, nil
	}}
	defer transport.CloseIdleConnections()
	resp, err := transport.RoundTrip(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if got := resp.Header.Get("Syncem-Version"); resp.StatusCode != http.StatusOK || got != version {
		return fmt.Errorf("/healthz returned %s, version %q (expected %s)", resp.Status, got, version)
	}
	return nil
}

func checkPeer(conn *net.UnixConn, pid int) error {
	raw, err := conn.SyscallConn()
	if err != nil {
		return err
	}
	var peer *unix.Ucred
	var peerErr error
	if err := raw.Control(func(fd uintptr) { peer, peerErr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED) }); err != nil {
		return err
	}
	if peerErr != nil {
		return peerErr
	}
	if int(peer.Pid) != pid {
		return fmt.Errorf("health endpoint does not belong to service PID %d", pid)
	}
	return nil
}
