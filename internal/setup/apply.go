package setup

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/client"
	"github.com/Thanhbinh1905/syncem/internal/cluster"
	"github.com/Thanhbinh1905/syncem/internal/control"
	"github.com/Thanhbinh1905/syncem/internal/tailnet"
)

func (r Runner) apply(ctx context.Context, f form, s service, role, admin, password string, join control.JoinCode) error {
	joining := s.configured == "" && role == "join"
	if joining {
		s.env.set("SYNCEM_JOIN", join.Encode())
	}
	f.say("starting")
	var err error
	if r.start == nil {
		err = s.install(ctx, f)
	} else {
		err = r.start(ctx, s)
	}
	if joining {
		defer func() {
			if clearErr := s.env.clearJoin(join.Encode()); clearErr != nil {
				f.say("clearJoin", s.env.path, clearErr)
			}
		}()
	}
	if err != nil {
		if joining {
			f.say("memberFailed", display(join.ClusterID))
			f.say("unreachable")
		}
		return err
	}
	if s.configured != "" {
		if err := s.confirmVersion(ctx, f); err != nil {
			return err
		}
	}
	local := &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer local.CloseIdleConnections()
	addr := s.address()
	c, err := client.New(addr, "", local)
	if err != nil {
		return err
	}
	waitCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	var id client.Identity
	var member cluster.Identity
	var ready bool
	for {
		id, err = c.Identity(waitCtx)
		if joining {
			member, _ = cluster.LoadIdentity(filepath.Join(s.stateDir, "node.json"))
			ready = member.Role == cluster.RoleMember && id.Cluster == member.ClusterID && id.Node == member.NodeID
		} else {
			ready = err == nil
		}
		if ready {
			break
		}
		select {
		case <-waitCtx.Done():
		case <-time.After(250 * time.Millisecond):
			continue
		}
		break
	}
	if joining {
		if member.Role != cluster.RoleMember || member.ClusterID != join.ClusterID {
			f.say("memberFailed", display(join.ClusterID))
			f.say("unreachable")
			return f.err("notReady", addr, s.journal())
		}
		f.say("memberOK", display(member.ClusterID))
	}
	if !ready {
		if joining {
			f.say("unreachable")
		}
		return f.err("notReady", addr, s.journal())
	}
	if joining || s.configured == "join" {
		return reportReachability(ctx, f, s, id)
	}
	if s.configured == "" {
		if s.legacyHost() {
			admin, password = s.env.get("SYNCEM_USER"), s.env.get("SYNCEM_PASSWORD")
		} else if err := createAdmin(ctx, f, s, id, local, admin, password); err != nil {
			return err
		}
		if err := r.Login(ctx, Login{Server: addr, User: admin, Password: password, RunAs: s.loginUser(), Plain: f.plain, NonInteractive: true}); err != nil {
			f.say("web", addr)
			return fmt.Errorf("%w; syncem login %s --user %s", err, addr, display(admin))
		}
		f.say("signedIn", display(control.NormalizeName(admin)))
	}
	f.say("web", addr)
	f.say("next")
	return nil
}

func (s service) loginUser() string {
	if s.scope == "system" && s.uid != 0 {
		return s.owner
	}
	return ""
}

func createAdmin(ctx context.Context, f form, s service, id client.Identity, hc *http.Client, admin, password string) error {
	addr := s.address()
	code, err := readLine(filepath.Join(s.stateDir, "setup-code"), 256)
	if err != nil {
		return err
	}
	clusterID, err := control.StoredClusterID(filepath.Join(s.stateDir, "control.json"))
	if err != nil {
		return err
	}
	if id.Node != id.Control || clusterID != id.Cluster {
		return f.err("notReady", addr, s.journal())
	}
	values := url.Values{"code": {code}, "user": {admin}, "password": {password}, "confirm": {password}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, addr+"/setup", strings.NewReader(values.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/" {
		return f.err("adminRejected", addr, res.StatusCode, s.journal())
	}
	if err := os.Remove(filepath.Join(s.stateDir, "setup-code")); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func reportReachability(ctx context.Context, f form, s service, id client.Identity) error {
	settings, err := cluster.LoadSettings(filepath.Join(s.stateDir, "access.json"), "")
	if err != nil {
		return err
	}
	if settings.RelayNote != "" {
		f.say("dns", display(settings.RelayNote))
	}
	settings.Extra = append(settings.Extra, strings.FieldsFunc(s.env.get("SYNCEM_ADVERTISE"), func(r rune) bool { return r == ',' })...)
	_, port, _ := strings.Cut(s.address(), "127.0.0.1:")
	probe, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	for _, a := range cluster.Addresses(settings, tailnet.Detect(probe, port), "") {
		c, err := client.New(a.URL, "", nil)
		if err != nil {
			continue
		}
		remote, err := c.Identity(probe)
		if err == nil && remote.Node == id.Node && remote.Cluster == id.Cluster {
			f.say("remoteOK", display(c.Server()))
			return nil
		}
	}
	f.say("localOnly")
	return nil
}

func (e envFile) clearJoin(code string) error {
	b, err := os.ReadFile(e.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	e.lines = strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	if e.get("SYNCEM_JOIN") != code {
		return nil
	}
	e.remove("SYNCEM_JOIN")
	return control.WriteFileAtomic(e.path, []byte(strings.Join(e.lines, "\n")+"\n"))
}
