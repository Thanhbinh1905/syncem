package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"log/slog"
	"math"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/app"
	"github.com/Thanhbinh1905/syncem/internal/config"
	"github.com/Thanhbinh1905/syncem/internal/control"
	"github.com/Thanhbinh1905/syncem/internal/policy"
)

const (
	admin    = "alex"
	password = "demo-password-1"
)

type node struct {
	name   string
	domain string
	url    string // the plain HTTP listener on loopback
	root   string
	app    *app.App
	srv    *http.Server
}

// startNode runs a node named name whose public address is https://domain.
// The browser reaches that domain through the proxy; the node itself never
// gets a certificate.
func startNode(ctx context.Context, dir, name, domain, join string) (*node, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	n := &node{name: name, domain: domain, url: "http://" + ln.Addr().String(),
		root: filepath.Join(dir, name, "drive")}
	state := filepath.Join(dir, name, "state")
	for _, d := range []string{n.root, state} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, err
		}
	}
	settings, err := json.Marshal(map[string]string{"name": name, "domain": domain, "tls_addr": "127.0.0.1:0"})
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(state, "access.json"), settings, 0o600); err != nil {
		return nil, err
	}
	cfg := config.Server{
		Addr:          ln.Addr().String(),
		Root:          n.root,
		StateDir:      state,
		Join:          join,
		ACMEDirectory: "http://127.0.0.1:1/directory",
	}
	if join == "" {
		cfg.User, cfg.Password = admin, password
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	a, err := app.New(ctx, cfg, log, "demo")
	if errors.Is(err, app.ErrJoined) {
		a, err = app.New(ctx, cfg, log, "demo")
	}
	if err != nil {
		return nil, err
	}
	n.app = a
	n.srv = &http.Server{Handler: a.Router, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = n.srv.Serve(ln) }()
	return n, nil
}

func (n *node) close() {
	_ = n.srv.Close()
	n.app.Close()
}

func startCluster(ctx context.Context, dir string) (pc, laptop *node, err error) {
	if pc, err = startNode(ctx, dir, "pc", "pc.example.com", ""); err != nil {
		return nil, nil, err
	}
	code, _, err := pc.app.Control.CreateJoinCode([]string{pc.url})
	if err != nil {
		return nil, nil, err
	}
	if laptop, err = startNode(ctx, dir, "laptop", "laptop.example.com", code); err != nil {
		return nil, nil, err
	}
	if err := waitFor(func() bool { return laptop.app.Member.Policy().Version > 0 && pc.app.Control.Online(laptop.app.NodeID) }); err != nil {
		return nil, nil, fmt.Errorf("laptop joining: %w", err)
	}
	if err := fillDrives(pc.root, laptop.root); err != nil {
		return nil, nil, err
	}
	ctl := pc.app.Control
	const gb = 1 << 30
	people := map[string][]policy.Grant{
		"sam": {
			{NodeID: pc.app.NodeID, Path: "/Photos", Access: policy.Read},
			{NodeID: laptop.app.NodeID, Path: "/Photos", Access: policy.Write, Quota: 20 * gb, Links: true},
		},
		"robin": {
			{NodeID: pc.app.NodeID, Path: "/Documents/Shared", Access: policy.Write, Quota: 5 * gb},
		},
	}
	for _, name := range []string{"sam", "robin"} {
		token, _, err := ctl.CreateInvite(control.InviteSpec{Name: name, Grants: people[name]})
		if err != nil {
			return nil, nil, err
		}
		if _, err := ctl.AcceptInvite(token, password); err != nil {
			return nil, nil, err
		}
	}
	return pc, laptop, waitFor(func() bool { return laptop.app.Member.Policy().Version >= ctl.Policy().Version })
}

func waitFor(cond func() bool) error {
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if cond() {
			return nil
		}
	}
	return errors.New("timed out")
}

// fillDrives writes the demo files. Ages set the modification times, so the
// newest-first listing reads like a lived-in drive.
func fillDrives(pc, laptop string) error {
	type item struct {
		path string
		age  time.Duration
		size int
	}
	day := 24 * time.Hour
	files := map[string][]item{
		pc: {
			{"Documents/Shared/Household budget 2026.xlsx", 3 * day, 48_213},
			{"Documents/Shared/Apartment lease.pdf", 40 * day, 1_204_551},
			{"Documents/Tax return 2025.pdf", 12 * day, 845_002},
			{"Documents/Passport scan.pdf", 90 * day, 2_310_114},
			{"Music/Field recordings/Rain on the roof.flac", 30 * day, 31_550_201},
			{"Music/Field recordings/Harbour at dawn.flac", 31 * day, 28_120_004},
			{"Projects/garden-planner/README.md", 2 * day, 3_412},
			{"Recipes.md", 5 * time.Hour, 6_204},
			{"Backup of phone contacts.vcf", 20 * day, 88_120},
		},
		laptop: {
			{"Work/Quarterly report.pdf", 4 * day, 1_904_877},
			{"Work/Slides draft.key", 6 * day, 12_480_335},
			{"Videos/Birthday 2026.mp4", 60 * day, 412_000_512},
			{"notes.txt", 8 * time.Hour, 2_410},
		},
	}
	now := time.Now()
	for root, list := range files {
		for _, it := range list {
			if err := writeSized(filepath.Join(root, it.path), it.size, now.Add(-it.age)); err != nil {
				return err
			}
		}
	}
	photos := []struct {
		dir, name string
		seed      int
	}{
		{"pc/Photos/Garden", "Tomatoes.jpg", 1},
		{"pc/Photos/Garden", "First harvest.jpg", 2},
		{"laptop/Photos/Iceland 2026", "Glacier lagoon.jpg", 3},
		{"laptop/Photos/Iceland 2026", "Black sand beach.jpg", 4},
		{"laptop/Photos/Iceland 2026", "Northern lights.jpg", 5},
		{"laptop/Photos/Iceland 2026", "Waterfall.jpg", 6},
		{"laptop/Photos/Iceland 2026", "Road to Vik.jpg", 7},
		{"laptop/Photos/Iceland 2026", "Basalt columns.jpg", 8},
	}
	roots := map[string]string{"pc": pc, "laptop": laptop}
	for i, p := range photos {
		node, rest, _ := strings.Cut(p.dir, "/")
		path := filepath.Join(roots[node], rest, p.name)
		if err := writePhoto(path, p.seed, now.Add(-time.Duration(i+1)*7*time.Hour)); err != nil {
			return err
		}
	}
	for _, root := range []string{pc, laptop} {
		if _, err := dateFolders(root); err != nil {
			return err
		}
	}
	return nil
}

// dateFolders gives each folder under dir the time of its newest file and
// returns that time.
func dateFolders(dir string) (time.Time, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return time.Time{}, err
	}
	var newest time.Time
	for _, e := range entries {
		var t time.Time
		if e.IsDir() {
			t, err = dateFolders(filepath.Join(dir, e.Name()))
		} else {
			var info os.FileInfo
			info, err = e.Info()
			if info != nil {
				t = info.ModTime()
			}
		}
		if err != nil {
			return time.Time{}, err
		}
		if t.After(newest) {
			newest = t
		}
	}
	return newest, os.Chtimes(dir, newest, newest)
}

func writeSized(path string, size int, mtime time.Time) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := f.Truncate(int64(size)); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Chtimes(path, mtime, mtime)
}

func writePhoto(path string, seed int, mtime time.Time) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	skies := [][2]color.RGBA{
		{{0xf6, 0xd3, 0x65, 255}, {0xfd, 0xa0, 0x85, 255}},
		{{0x84, 0xfa, 0xb0, 255}, {0x8f, 0xd3, 0xf4, 255}},
		{{0xa1, 0xc4, 0xfd, 255}, {0xc2, 0xe9, 0xfb, 255}},
		{{0x30, 0x3a, 0x52, 255}, {0x9e, 0xa7, 0xc6, 255}},
		{{0x0b, 0x1a, 0x3a, 255}, {0x2e, 0xc4, 0x8a, 255}},
		{{0x89, 0xf7, 0xfe, 255}, {0x66, 0xa6, 0xff, 255}},
		{{0xfc, 0xcb, 0x90, 255}, {0xd5, 0x7e, 0xeb, 255}},
		{{0x5e, 0x72, 0x8a, 255}, {0xc9, 0xd6, 0xdf, 255}},
	}
	sky := skies[(seed-1)%len(skies)]
	const w, h = 960, 720
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	ridge := func(x, base, amp, freq float64) float64 {
		return base + amp*math.Sin(x*freq+float64(seed)) + amp/3*math.Sin(x*freq*3.1+float64(seed*2))
	}
	for y := range h {
		t := float64(y) / h
		for x := range w {
			c := mix(sky[0], sky[1], t)
			fx := float64(x)
			if float64(y) > ridge(fx, h*0.48, 60, 0.006) {
				c = mix(color.RGBA{0x3b, 0x4a, 0x5c, 255}, sky[1], 0.35)
			}
			if float64(y) > ridge(fx, h*0.62, 40, 0.011) {
				c = mix(color.RGBA{0x1f, 0x2b, 0x33, 255}, sky[0], 0.15)
			}
			if y > h*3/4 {
				c = mix(mix(sky[1], color.RGBA{0x10, 0x30, 0x50, 255}, 0.4), color.RGBA{0x05, 0x10, 0x20, 255}, (t-0.75)*2)
			}
			img.SetRGBA(x, y, c)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: 85}); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Chtimes(path, mtime, mtime)
}

func mix(a, b color.RGBA, t float64) color.RGBA {
	t = max(0, min(1, t))
	l := func(x, y uint8) uint8 { return uint8(float64(x)*(1-t) + float64(y)*t) }
	return color.RGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), 255}
}
