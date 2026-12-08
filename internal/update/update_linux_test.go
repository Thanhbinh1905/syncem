package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"aead.dev/minisign"

	"github.com/Thanhbinh1905/syncem/internal/release"
)

func TestCheck(t *testing.T) {
	opts, out := fixture(t)
	opts.Check = true
	opts.Source = fakeRelease(t, nil, false)
	if err := runFixture(t, opts); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Installed: v1.2.3", "Latest:    v1.10.0", "Owner:     user", "Units:     none"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output missing %q: %s", want, out)
		}
	}
}

func TestUnrecordedBinaryIsRefused(t *testing.T) {
	opts, _ := fixture(t)
	if err := os.Remove(opts.UserRecord); err != nil {
		t.Fatal(err)
	}
	if err := runFixture(t, opts); err == nil || !strings.Contains(err.Error(), "sh install.sh --user") {
		t.Fatalf("expected installer guidance, got %v", err)
	}
}

func TestSecondUpdaterCannotTakeLock(t *testing.T) {
	opts, _ := fixture(t)
	f, err := lock(install{Binary: opts.Binary})
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	opts.Source = fakeRelease(t, nil, false)
	if err := runFixture(t, opts); err == nil || !strings.Contains(err.Error(), "could not take update lock") {
		t.Fatalf("expected lock refusal, got %v", err)
	}
}

func TestSignedUpgrade(t *testing.T) {
	opts, out := fixture(t)
	old, err := os.ReadFile(opts.Binary)
	if err != nil {
		t.Fatal(err)
	}
	candidate := []byte("#!/bin/sh\necho syncem v1.10.0\n")
	opts.Source = fakeRelease(t, makeArchive(t, candidate), false)
	if err := runFixture(t, opts); err != nil {
		t.Fatal(err)
	}
	assertFile(t, opts.Binary, candidate)
	assertFile(t, opts.Binary+".previous", old)
	if !strings.Contains(out.String(), "Installed v1.10.0") {
		t.Fatal(out.String())
	}
}

func TestRestoreKeptBinary(t *testing.T) {
	opts, _ := fixture(t)
	previous := []byte("#!/bin/sh\necho syncem v1.2.2\n")
	write(t, opts.Binary+".previous", previous, 0o755)
	opts.Rollback = true
	if err := runFixture(t, opts); err != nil {
		t.Fatal(err)
	}
	assertFile(t, opts.Binary, previous)
}

func TestFailedHealthRestoresPreviousBinary(t *testing.T) {
	opts, _ := fixture(t)
	write(t, opts.UserRecord, fmt.Appendf(nil, `{"binary_path":%q,"scope":"user","units":["syncem.service"],"version":"v1.2.3"}`, opts.Binary), 0o600)
	old, err := os.ReadFile(opts.Binary)
	if err != nil {
		t.Fatal(err)
	}
	candidate := []byte("#!/bin/sh\necho syncem v1.10.0\n")
	opts.Source = fakeRelease(t, makeArchive(t, candidate), false)
	manager := &failedService{t: t, binary: opts.Binary, old: old, candidate: candidate}
	info, err := os.Stat(opts.Binary)
	if err != nil {
		t.Fatal(err)
	}
	if err := run(t.Context(), opts, info, manager); err == nil || !strings.Contains(err.Error(), "restored v1.2.3") || !strings.Contains(err.Error(), "health check failed") {
		t.Fatalf("expected failed update with restoration, got %v", err)
	}
	if !slices.Equal(manager.calls, []string{"list", "try-restart", "check-health", "restart", "check-health"}) {
		t.Fatalf("unexpected systemd calls: %v", manager.calls)
	}
	assertFile(t, opts.Binary, old)
}

type failedService struct {
	t              *testing.T
	binary         string
	old, candidate []byte
	calls          []string
}

func (f *failedService) active(_ context.Context, i install) ([]string, error) {
	f.calls = append(f.calls, "list")
	return i.Units, nil
}
func (f *failedService) restart(_ context.Context, _ string, units []string, action string) error {
	f.calls = append(f.calls, action)
	if !slices.Equal(units, []string{"syncem.service"}) {
		f.t.Fatalf("unexpected units: %v", units)
	}
	if action == "try-restart" {
		assertFile(f.t, f.binary, f.candidate)
	} else {
		assertFile(f.t, f.binary, f.old)
	}
	return nil
}
func (f *failedService) wait(_ context.Context, _ string, _ []string, version string) error {
	f.calls = append(f.calls, "check-health")
	switch version {
	case "v1.2.3":
		return nil
	case "v1.10.0":
		return errors.New("health check failed")
	default:
		f.t.Fatalf("unexpected health version: %s", version)
		return nil
	}
}

func TestTamperedArchive(t *testing.T) {
	opts, _ := fixture(t)
	archive := makeArchive(t, []byte("#!/bin/sh\necho syncem v1.10.0\n"))
	opts.Source = fakeRelease(t, archive, false, true)
	if err := runFixture(t, opts); err == nil || !strings.Contains(err.Error(), "SHA-256 mismatch") {
		t.Fatalf("expected digest error, got %v", err)
	}
	assertFile(t, opts.Binary, []byte("#!/bin/sh\necho syncem v1.2.3\n"))
}

func TestBadReleaseSignature(t *testing.T) {
	opts, _ := fixture(t)
	old, err := os.ReadFile(opts.Binary)
	if err != nil {
		t.Fatal(err)
	}
	opts.Source = fakeRelease(t, nil, true)
	if err := runFixture(t, opts); err == nil || !strings.Contains(err.Error(), "signature verification failed") {
		t.Fatalf("expected a signature error, got %v", err)
	}
	assertFile(t, opts.Binary, old)
}

func assertFile(t *testing.T, path string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("read %s: %q, %v; want %q", path, got, err, want)
	}
}

func makeArchive(t *testing.T, binary []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "./syncem", Mode: 0o755, Size: int64(len(binary))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(binary); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func runFixture(t *testing.T, opts Options) error {
	t.Helper()
	info, err := os.Stat(opts.Binary)
	if err != nil {
		t.Fatal(err)
	}
	return run(t.Context(), opts, info, systemd{})
}

func fixture(t *testing.T) (Options, *bytes.Buffer) {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	live := filepath.Join(dir, "syncem")
	write(t, live, []byte("#!/bin/sh\necho syncem v1.2.3\n"), 0o755)
	record := filepath.Join(dir, "install.json")
	write(t, record, fmt.Appendf(nil, `{"binary_path":%q,"scope":"user","units":[],"version":"v1.2.3"}`, live), 0o600)
	var out bytes.Buffer
	return Options{Binary: live, Installed: "v1.2.3", UserRecord: record, Confirm: func() error { return nil }, Output: &out}, &out
}

func write(t *testing.T, path string, data []byte, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, data, mode); err != nil {
		t.Fatal(err)
	}
}

func fakeRelease(t *testing.T, archive []byte, badSig bool, tamper ...bool) release.Source {
	t.Helper()
	pub, key, err := minisign.GenerateEdDSAKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	name := "syncem_linux_" + runtime.GOARCH + ".tar.gz"
	manifest := fmt.Appendf(nil, `{"version":"v1.10.0","assets":[{"name":%q,"os":"linux","arch":%q,"size":%d,"sha256":"%x"}]}`, name, runtime.GOARCH, max(len(archive), 1), sha256.Sum256(archive))
	if len(tamper) != 0 && tamper[0] {
		archive[len(archive)-1] ^= 1
	}
	sig := minisign.Sign(key, manifest)
	if badSig {
		sig = []byte("not a signature")
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /latest", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/tag/v1.10.0", http.StatusFound)
	})
	mux.HandleFunc("GET /tag/v1.10.0", func(http.ResponseWriter, *http.Request) {})
	mux.HandleFunc("GET /download/v1.10.0/manifest.json", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(manifest) })
	mux.HandleFunc("GET /download/v1.10.0/manifest.json.minisig", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(sig) })
	mux.HandleFunc("GET /download/v1.10.0/"+name, func(w http.ResponseWriter, _ *http.Request) {
		if archive == nil {
			t.Error("unexpected archive download")
		}
		_, _ = w.Write(archive)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return release.NewSource(srv.Client(), srv.URL, pub.String())
}
