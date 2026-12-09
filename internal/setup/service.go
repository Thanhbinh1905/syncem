package setup

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/Thanhbinh1905/syncem/deployments/systemd"
	"github.com/Thanhbinh1905/syncem/internal/cluster"
	"github.com/Thanhbinh1905/syncem/internal/config"
	"github.com/Thanhbinh1905/syncem/internal/control"
)

type service struct {
	scope, home, owner, confDir, unitDir, stateDir, binary, version string
	uid                                                             int
	env                                                             envFile
	configured                                                      string
}

func (r Runner) service(f form, scope string) (service, error) {
	if runtime.GOOS != "linux" {
		return service{}, f.err("linuxOnly")
	}
	s := service{scope: scope, home: r.Home, binary: r.Binary, version: r.Version}
	switch scope {
	case "user":
		u, err := user.Current()
		if err != nil {
			return service{}, err
		}
		s.owner = u.Username
		s.confDir = filepath.Join(r.Home, ".config", "syncem")
		s.unitDir = userUnitDir(r.Home)
	case "system":
		if os.Geteuid() != 0 {
			return service{}, f.err("needRoot")
		}
		u, err := user.Lookup(cmp.Or(r.SudoUser, "root"))
		if err != nil {
			return service{}, err
		}
		s.uid, err = strconv.Atoi(u.Uid)
		if err != nil {
			return service{}, err
		}
		s.owner, s.home = u.Username, u.HomeDir
		s.confDir, s.unitDir = filepath.Dir(config.SystemServerEnvFile), systemUnitDir
	default:
		return service{}, f.err("badScope")
	}
	s.setFilePaths()
	return s, nil
}

func (s *service) setFilePaths() {
	if s.scope == "system" {
		s.stateDir = "/var/lib/syncem"
		s.env.path = filepath.Join(s.confDir, filepath.Base(config.SystemServerEnvFile))
	} else {
		s.stateDir = filepath.Join(s.home, ".local", "state", "syncem")
		s.env.path = filepath.Join(s.confDir, "server.env")
	}
}

func (s *service) load() error {
	if err := s.env.read(); err != nil {
		return err
	}
	return s.loadRole()
}

func (s *service) loadRole() error {
	if dir := s.env.get("SYNCEM_STATE_DIR"); dir != "" {
		s.stateDir = dir
	}
	id, err := cluster.LoadIdentity(filepath.Join(s.stateDir, "node.json"))
	if err != nil {
		return err
	}
	if id.Role == cluster.RoleMember {
		s.configured = "join"
		return nil
	}
	hasAdmin, err := control.HasAccounts(filepath.Join(s.stateDir, "control.json"))
	if err == nil && hasAdmin {
		s.configured = "host"
	}
	return err
}

func (s service) address() string {
	_, port, err := net.SplitHostPort(s.env.get("SYNCEM_ADDR"))
	if err != nil {
		port = "7460"
	}
	return "http://127.0.0.1:" + port
}

func (s service) root() string {
	return cmp.Or(s.env.get("SYNCEM_ROOT"), filepath.Join(s.home, "syncem"))
}
func (s service) legacyHost() bool {
	return s.env.get("SYNCEM_USER") != "" && s.env.get("SYNCEM_PASSWORD") != ""
}

func (s *service) setPaths(f form, root, port string) error {
	if rest, ok := strings.CutPrefix(root, "~/"); ok {
		root = filepath.Join(s.home, rest)
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	if strings.ContainsFunc(root+s.binary, unicode.IsControl) {
		return f.err("badPath")
	}
	if root != s.env.get("SYNCEM_ROOT") {
		s.env.set("SYNCEM_ROOT", root)
	}
	if port == "" && s.env.get("SYNCEM_ADDR") == "" {
		port = "7460"
	}
	if port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return f.err("badPort")
		}
		s.env.set("SYNCEM_ADDR", ":"+strconv.Itoa(n))
	}
	return nil
}

var dnsLabel = regexp.MustCompile(`(?i)^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

func (s *service) setJoinName(f form, name, relayName string) error {
	if !dnsLabel.MatchString(name) {
		return f.err("badName")
	}
	if relayName != "" {
		if len(relayName) > 253 {
			return f.err("badRelayName")
		}
		for label := range strings.SplitSeq(relayName, ".") {
			if !dnsLabel.MatchString(label) {
				return f.err("badRelayName")
			}
		}
	}
	s.env.set("SYNCEM_NAME", name)
	s.env.set("SYNCEM_RELAY_NAME", relayName)
	return nil
}

func (s service) journal() string {
	if s.scope == "user" {
		return "journalctl --user -u syncem"
	}
	return "journalctl -u syncem"
}

func (s service) install(ctx context.Context, f form) error {
	if _, err := exec.LookPath("systemctl"); err != nil {
		return f.err("linuxOnly")
	}
	root := s.root()
	if as := s.loginUser(); as != "" {
		if out, err := exec.CommandContext(ctx, "runuser", "-u", as, "--", "mkdir", "-p", "--", root).CombinedOutput(); err != nil {
			return fmt.Errorf("create shared folder: %w: %s", err, strings.TrimSpace(string(out)))
		}
	} else if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	if err := s.privateConfigDir(); err != nil {
		return err
	}
	if err := control.WriteFileAtomic(s.env.path, []byte(strings.Join(s.env.lines, "\n")+"\n")); err != nil {
		return err
	}
	unit := systemd.UserUnit
	if s.scope == "system" {
		unit = strings.NewReplacer("@USER@", s.owner, "@ROOT@", unitArg(root, false)).Replace(systemd.SystemUnit)
		unit = strings.Replace(unit, "ExecStart=/usr/local/bin/syncem serve", "ExecStart="+unitArg(s.binary, true)+" serve", 1)
	} else if s.binary != filepath.Join(s.home, ".local", "bin", "syncem") {
		unit = strings.Replace(unit, "ExecStart=%h/.local/bin/syncem serve", "ExecStart="+unitArg(s.binary, true)+" serve", 1)
	}
	if err := os.MkdirAll(s.unitDir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(s.unitDir, "syncem.service"), []byte(unit), 0o644); err != nil {
		return err
	}
	if err := s.recordUnit(); err != nil {
		return err
	}
	for _, args := range [][]string{{"daemon-reload"}, {"enable", "syncem"}, {"restart", "syncem"}} {
		if s.scope == "user" {
			args = append([]string{"--user"}, args...)
		}
		if out, err := exec.CommandContext(ctx, "systemctl", args...).CombinedOutput(); err != nil {
			return fmt.Errorf("systemctl %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
		}
	}
	if s.scope == "user" {
		out, _ := exec.CommandContext(ctx, "loginctl", "show-user", s.owner, "-p", "Linger", "--value").Output()
		if strings.TrimSpace(string(out)) != "yes" {
			f.say("linger", s.owner)
		}
	}
	return nil
}

func (s service) recordUnit() error {
	path := filepath.Join(s.confDir, "install.json")
	var record struct {
		Binary  string   `json:"binary_path"`
		Scope   string   `json:"scope"`
		Units   []string `json:"units"`
		Version string   `json:"version"`
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, &record); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	if record.Binary != s.binary || record.Scope != s.scope {
		return nil
	}
	if !slices.Contains(record.Units, "syncem.service") {
		record.Units = append(record.Units, "syncem.service")
	}
	record.Version = s.version
	b, err = json.Marshal(record)
	if err != nil {
		return err
	}
	return control.WriteFileAtomic(path, append(b, '\n'))
}

func unitArg(s string, exec bool) string {
	s = strings.ReplaceAll(s, "%", "%%")
	if exec {
		s = strings.ReplaceAll(s, "$", "$$")
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

type envFile struct {
	path       string
	lines      []string
	endsWithLF bool
}

func (e *envFile) read() error {
	b, err := os.ReadFile(e.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(b) > 0 {
		contents, end := strings.CutSuffix(string(b), "\n")
		e.lines, e.endsWithLF = strings.Split(contents, "\n"), end
	}
	return nil
}

func (e envFile) hasLegacyLogin() bool {
	return slices.ContainsFunc(e.lines, legacyLoginLine)
}

func (e *envFile) removeLegacyLogin() error {
	lines := make([]string, 0, len(e.lines))
	var contents strings.Builder
	for i, line := range e.lines {
		if legacyLoginLine(line) || (strings.HasPrefix(strings.TrimSpace(line), "# Login for the web page and for `syncem login`") &&
			i+1 < len(e.lines) && legacyLoginLine(e.lines[i+1])) {
			continue
		}
		lines = append(lines, line)
		contents.WriteString(line)
		if i+1 < len(e.lines) || e.endsWithLF {
			contents.WriteByte('\n')
		}
	}
	if err := control.WriteFileAtomic(e.path, []byte(contents.String())); err != nil {
		return err
	}
	e.lines = lines
	return nil
}

func legacyLoginLine(line string) bool {
	key, _, ok := strings.Cut(line, "=")
	key = strings.TrimSpace(key)
	return ok && (key == "SYNCEM_USER" || key == "SYNCEM_PASSWORD")
}

func (e envFile) get(key string) string {
	var value string
	for _, line := range e.lines {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), key+"="); ok {
			value = strings.TrimSpace(v)
			if unquoted, err := strconv.Unquote(value); err == nil && strings.HasPrefix(value, `"`) {
				value = unquoted
			} else if len(value) >= 2 && value[0] == '\'' && value[len(value)-1] == '\'' {
				value = value[1 : len(value)-1]
			}
		}
	}
	return value
}

func (e *envFile) remove(key string) {
	e.lines = slices.DeleteFunc(e.lines, func(line string) bool { return strings.HasPrefix(strings.TrimSpace(line), key+"=") })
}

func (e *envFile) set(key, value string) {
	e.remove(key)
	e.lines = append(e.lines, key+`="`+strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(value)+`"`)
}
