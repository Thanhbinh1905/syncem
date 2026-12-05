// Package node is this machine's runtime: its access settings, the listeners
// they start, the addresses it advertises and the reachability check.
package node

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/cluster"
	"github.com/Thanhbinh1905/syncem/internal/policy"
	"github.com/Thanhbinh1905/syncem/internal/relay"
	"github.com/Thanhbinh1905/syncem/internal/tailnet"
	"github.com/Thanhbinh1905/syncem/internal/transport"
)

// Runtime owns the access settings and applies them.
type Runtime struct {
	path   string
	port   string
	sup    *transport.Supervisor
	client *http.Client
	log    *slog.Logger
	extra  []string // addresses from the environment, always advertised

	updating  sync.Mutex // held through a whole Update
	mu        sync.Mutex
	settings  cluster.Settings
	tailscale tailnet.Serve
	onChange  func()
}

// New loads nothing itself: pass the settings read at start. port is the plain
// HTTP port Tailscale Serve may point at. extra are addresses always advertised.
func New(path string, s cluster.Settings, port string, extra []string, sup *transport.Supervisor, client *http.Client, log *slog.Logger) *Runtime {
	return &Runtime{path: path, settings: s, port: port, extra: extra, sup: sup, client: client, log: log, onChange: func() {}}
}

// OnChange sets what runs when the name or addresses change: a heartbeat on a
// member, an update of its own node on the control.
func (r *Runtime) OnChange(fn func()) {
	r.mu.Lock()
	r.onChange = fn
	r.mu.Unlock()
}

// Start applies the settings and watches Tailscale until ctx ends.
func (r *Runtime) Start(ctx context.Context) {
	r.sup.Apply(r.Settings())
	r.refreshTailscale(ctx)
	go func() {
		t := time.NewTicker(time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				r.refreshTailscale(ctx)
			}
		}
	}()
}

func (r *Runtime) refreshTailscale(ctx context.Context) {
	ts := tailnet.Detect(ctx, r.port)
	r.mu.Lock()
	changed := ts != r.tailscale
	r.tailscale = ts
	fn := r.onChange
	r.mu.Unlock()
	if changed {
		if ts.URL != "" {
			r.log.Info("tailscale serve detected", "url", ts.URL, "funnel", ts.Funnel)
		}
		fn()
	}
}

// Settings returns the current access settings.
func (r *Runtime) Settings() cluster.Settings {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.settings
}

// Name is this node's display name.
func (r *Runtime) Name() string { return r.Settings().Name }

// Tailscale is what Tailscale Serve offers for this node.
func (r *Runtime) Tailscale() tailnet.Serve {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.tailscale
}

// Addresses lists how to reach this node.
func (r *Runtime) Addresses() []policy.Addr {
	r.mu.Lock()
	s, ts := r.settings, r.tailscale
	r.mu.Unlock()
	for _, e := range r.extra {
		if !slices.Contains(s.Extra, e) {
			s.Extra = append(s.Extra, e)
		}
	}
	var via string
	if p, err := relay.ParsePairing(s.RelayCode); err == nil {
		via = p.Addr
	}
	return cluster.Addresses(s, ts, via)
}

// Update checks, saves and applies new settings.
func (r *Runtime) Update(s cluster.Settings) (cluster.Settings, error) {
	return r.UpdateFrom(nil, s)
}

// ErrStale is returned by UpdateFrom when the settings changed since base was read.
var ErrStale = errors.New("settings changed since they were read")

// UpdateFrom is Update that first checks the settings still equal base, when
// base is given, so an edit made from an old copy cannot undo a newer one.
func (r *Runtime) UpdateFrom(base *cluster.Settings, s cluster.Settings) (cluster.Settings, error) {
	s, err := s.Normalize()
	if err != nil {
		return s, err
	}
	// One update at a time, so the saved file, the settings and the listeners agree.
	r.updating.Lock()
	defer r.updating.Unlock()
	if base != nil && !base.Equal(r.Settings()) {
		return s, ErrStale
	}
	if err := cluster.SaveSettings(r.path, s); err != nil {
		return s, err
	}
	r.mu.Lock()
	r.settings = s
	fn := r.onChange
	r.mu.Unlock()
	r.sup.Apply(s)
	fn()
	return s, nil
}

// Port is the plain HTTP port Tailscale Serve should point at.
func (r *Runtime) Port() string { return r.port }

// Status reports the listeners.
func (r *Runtime) Status() transport.Status { return r.sup.Status() }

// CheckResult is one address tried by Check.
type CheckResult struct {
	URL   string `json:"url"`
	Kind  string `json:"kind"`
	OK    bool   `json:"ok"`
	Ms    int64  `json:"ms"`
	Error string `json:"error,omitempty"`
}

// Check fetches each address's ping from this machine over the real network and
// confirms it reaches this node. Through a relay, that is a true outside path.
func (r *Runtime) Check(ctx context.Context, nodeID string) []CheckResult {
	addrs := r.Addresses()
	out := make([]CheckResult, len(addrs))
	var wg sync.WaitGroup
	for i, a := range addrs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out[i] = r.check(ctx, a, nodeID)
		}()
	}
	wg.Wait()
	return out
}

func (r *Runtime) check(ctx context.Context, a policy.Addr, nodeID string) CheckResult {
	res := CheckResult{URL: a.URL, Kind: a.Kind}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.URL+"/__syncem/ping", nil)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	resp, err := r.client.Do(req)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	defer resp.Body.Close()
	var body struct {
		Node string `json:"node"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&body); err != nil || resp.StatusCode != http.StatusOK {
		res.Error = "unexpected answer: " + resp.Status
		return res
	}
	if body.Node != nodeID {
		res.Error = "this address reaches another machine"
		return res
	}
	res.OK, res.Ms = true, time.Since(start).Milliseconds()
	return res
}
