package cluster

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/control"
	"github.com/Thanhbinh1905/syncem/internal/policy"
)

// ErrRemoved means the control no longer knows this node.
var ErrRemoved = errors.New("this machine was removed from the cluster")

// HeartbeatEvery is how often a member reports its addresses.
const HeartbeatEvery = 30 * time.Second

// Member follows the control's policy and reports this node's addresses.
type Member struct {
	id         Identity
	cache      string
	client     *http.Client
	log        *slog.Logger
	report     func() Heartbeat
	applyRelay func(context.Context, string, string) error

	pol     atomic.Pointer[policy.Policy]
	removed atomic.Bool
	mu      sync.Mutex
	working string // the control URL that answered last
}

// NewMember loads the last cached policy so the node can serve right away.
func NewMember(id Identity, cachePath string, client *http.Client, log *slog.Logger, report func() Heartbeat, applyRelay func(context.Context, string, string) error) *Member {
	m := &Member{id: id, cache: cachePath, client: client, log: log, report: report, applyRelay: applyRelay}
	var p policy.Policy
	if err := readJSON(cachePath, &p); err == nil && p.ClusterID == id.ClusterID {
		m.pol.Store(p.Index())
	} else {
		m.pol.Store((&policy.Policy{ClusterID: id.ClusterID, ControlKey: id.ControlKey, ControlNode: id.ControlNode}).Index())
	}
	return m
}

// Policy is the last policy received from the control.
func (m *Member) Policy() *policy.Policy { return m.pol.Load() }

// NodeID is this node's ID.
func (m *Member) NodeID() string { return m.id.NodeID }

// Removed reports whether the control said this node is no longer part of the cluster.
func (m *Member) Removed() bool { return m.removed.Load() }

// ControlURLs are the addresses to try for the control: the ones it last
// published first, then the ones from the join code.
func (m *Member) ControlURLs() []string {
	var out []string
	if n, ok := m.Policy().Node(m.id.ControlNode); ok {
		for _, a := range n.Addrs {
			out = append(out, a.URL)
		}
	}
	for _, u := range m.id.ControlURLs {
		if !slices.Contains(out, u) {
			out = append(out, u)
		}
	}
	m.mu.Lock()
	w := m.working
	m.mu.Unlock()
	if i := slices.Index(out, w); i > 0 {
		out = append([]string{w}, slices.Delete(out, i, i+1)...)
	}
	return out
}

// Run follows the policy and sends heartbeats until ctx ends.
func (m *Member) Run(ctx context.Context) {
	go m.heartbeats(ctx)
	backoff := time.Second
	for ctx.Err() == nil {
		err := m.poll(ctx)
		switch {
		case err == nil:
			backoff = time.Second
			continue
		case errors.Is(err, ErrRemoved):
			if !m.removed.Swap(true) {
				m.log.Warn("the control removed this machine; nobody can sign in here until it joins again")
				m.pol.Store((&policy.Policy{ClusterID: m.id.ClusterID, ControlKey: m.id.ControlKey, ControlNode: m.id.ControlNode}).Index())
				_ = os.Remove(m.cache)
			}
			backoff = time.Minute
		case ctx.Err() == nil:
			m.log.Debug("policy poll failed", "err", err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 30*time.Second)
	}
}

// poll waits for a newer policy from the first control URL that answers.
func (m *Member) poll(ctx context.Context) error {
	var lastErr error
	for _, base := range m.ControlURLs() {
		u := base + "/api/cluster/policy?v=" + strconv.FormatInt(m.Policy().Version, 10)
		reqCtx, cancel := context.WithTimeout(ctx, 40*time.Second)
		p, err := m.fetchPolicy(reqCtx, u)
		cancel()
		if err != nil {
			lastErr = err
			if errors.Is(err, ErrRemoved) {
				return err
			}
			continue
		}
		m.setWorking(base)
		m.removed.Store(false)
		pairing := p.RelayCode
		p.RelayCode = ""
		if p.Version != m.Policy().Version {
			m.pol.Store(p.Index())
			if err := writeJSON(m.cache, p); err != nil {
				m.log.Warn("cannot cache the policy", "err", err)
			}
		}
		if p.RelayName != "" {
			if err := m.applyRelay(ctx, p.RelayName, pairing); err != nil {
				m.log.Warn("cannot apply relay name from control", "err", err)
			}
		}
		return nil
	}
	if lastErr == nil {
		lastErr = errors.New("no control address")
	}
	return lastErr
}

// PolicyForVersion reads the current policy without waiting for the background poll.
func (m *Member) PolicyForVersion(ctx context.Context, version int64) (*policy.Policy, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	for _, base := range m.ControlURLs() {
		if m.Removed() {
			return nil, ErrRemoved
		}
		if ctx.Err() != nil {
			break
		}
		if p := m.Policy(); p.Version >= version {
			return p, nil
		}
		p, err := m.fetchPolicy(ctx, base+"/api/cluster/policy")
		if errors.Is(err, ErrRemoved) || m.Removed() {
			return nil, ErrRemoved
		}
		if latest := m.Policy(); latest.Version >= version && (err != nil || latest.Version >= p.Version) {
			return latest, nil
		}
		if err == nil && p.Version >= version {
			return p.Index(), nil
		}
	}
	return nil, errors.New("policy version unavailable")
}

func (m *Member) fetchPolicy(ctx context.Context, u string) (*policy.Policy, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	m.authorize(req)
	resp, err := m.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized && resp.Header.Get("X-Syncem-Cluster") == m.id.ClusterID {
		return nil, ErrRemoved
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("control answered %s", resp.Status)
	}
	var p policy.Policy
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(&p); err != nil {
		return nil, err
	}
	if p.ClusterID != m.id.ClusterID || !bytes.Equal(p.ControlKey, m.id.ControlKey) {
		return nil, errors.New("the control answered for another cluster")
	}
	return &p, nil
}

func (m *Member) setWorking(u string) {
	m.mu.Lock()
	m.working = u
	m.mu.Unlock()
}

func (m *Member) authorize(req *http.Request) {
	req.Header.Set("Authorization", "Node "+m.id.NodeID+":"+m.id.Secret)
}

// Heartbeat is the body of POST /api/cluster/heartbeat.
type Heartbeat struct {
	Name          string        `json:"name"`
	Addrs         []policy.Addr `json:"addrs"`
	Version       string        `json:"version"`
	AccessWarning bool          `json:"access_warning,omitempty"`
}

func (m *Member) heartbeats(ctx context.Context) {
	t := time.NewTicker(HeartbeatEvery)
	defer t.Stop()
	for {
		m.Beat(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Beat sends one heartbeat now, for example right after the access settings change.
func (m *Member) Beat(ctx context.Context) {
	body, _ := json.Marshal(m.report())
	for _, base := range m.ControlURLs() {
		reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, base+"/api/cluster/heartbeat", bytes.NewReader(body))
		if err != nil {
			cancel()
			continue
		}
		req.Header.Set("Content-Type", "application/json")
		m.authorize(req)
		resp, err := m.client.Do(req)
		cancel()
		if err != nil {
			continue
		}
		resp.Body.Close()
		if resp.StatusCode == http.StatusNoContent {
			m.setWorking(base)
			return
		}
	}
}

// FetchTheme downloads an installed theme's archive from the control.
func (m *Member) FetchTheme(ctx context.Context, hash string) (io.ReadCloser, error) {
	err := errors.New("no control address")
	for _, base := range m.ControlURLs() {
		req, rerr := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/cluster/themes/"+hash, nil)
		if rerr != nil {
			err = rerr
			continue
		}
		m.authorize(req)
		resp, rerr := m.client.Do(req)
		if rerr != nil {
			err = rerr
			continue
		}
		if resp.StatusCode == http.StatusOK {
			return resp.Body, nil
		}
		resp.Body.Close()
		err = fmt.Errorf("control answered %s", resp.Status)
	}
	return nil, err
}

// EndSession asks the control to end the session of a token, when a user logs
// out here. Passing the token proves the node holds that session.
func (m *Member) EndSession(ctx context.Context, tok string) error {
	body, _ := json.Marshal(map[string]string{"token": tok})
	err := errors.New("no control address")
	for _, base := range m.ControlURLs() {
		reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		req, rerr := http.NewRequestWithContext(reqCtx, http.MethodPost, base+"/api/cluster/end-session", bytes.NewReader(body))
		if rerr != nil {
			cancel()
			err = rerr
			continue
		}
		req.Header.Set("Content-Type", "application/json")
		m.authorize(req)
		resp, rerr := m.client.Do(req)
		cancel()
		if rerr != nil {
			err = rerr
			continue
		}
		resp.Body.Close()
		if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusNotFound {
			return nil
		}
		err = fmt.Errorf("%s: %s", base, resp.Status)
	}
	return err
}

// JoinRequest is the body of POST /api/cluster/join.
type JoinRequest struct {
	Secret    string        `json:"secret"`
	Name      string        `json:"name"`
	Addrs     []policy.Addr `json:"addrs"`
	Version   string        `json:"version"`
	RelayName string        `json:"relay_name,omitempty"`
}

// Join uses a join code to become a member of a cluster. It also returns the
// name the control gave this node, which differs from name when that was taken.
func Join(ctx context.Context, client *http.Client, code string, join JoinRequest) (Identity, control.Joined, error) {
	jc, err := control.ParseJoinCode(code)
	if err != nil {
		return Identity{}, control.Joined{}, err
	}
	join.Secret = jc.Secret
	body, _ := json.Marshal(join)
	var errs []string
	for _, base := range jc.URLs {
		reqCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, base+"/api/cluster/join", bytes.NewReader(body))
		if err != nil {
			cancel()
			errs = append(errs, base+": "+err.Error())
			continue
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			cancel()
			errs = append(errs, base+": "+err.Error())
			continue
		}
		var j control.Joined
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		cancel()
		if resp.StatusCode != http.StatusOK {
			// Only the control's own JSON answer means the code is wrong; a proxy or
			// the plain-HTTP guard on this address says nothing about the code.
			if resp.StatusCode == http.StatusBadRequest && strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") {
				return Identity{}, control.Joined{}, control.ErrBadCode
			}
			if resp.StatusCode == http.StatusConflict {
				var reply struct{ Error string }
				if json.Unmarshal(b, &reply) == nil && reply.Error != "" {
					return Identity{}, control.Joined{}, errors.New(reply.Error)
				}
			}
			errs = append(errs, base+": "+resp.Status)
			continue
		}
		if err := json.Unmarshal(b, &j); err != nil || j.ClusterID != jc.ClusterID {
			errs = append(errs, base+": unexpected answer")
			continue
		}
		if j.Name == "" {
			j.Name = join.Name
		}
		return Identity{Role: RoleMember, NodeID: j.NodeID, ClusterID: j.ClusterID, ControlURLs: jc.URLs,
			Secret: j.NodeSecret, ControlKey: j.ControlKey, ControlNode: j.ControlNode}, j, nil
	}
	return Identity{}, control.Joined{}, fmt.Errorf("cannot reach the control: %s", strings.Join(errs, "; "))
}
