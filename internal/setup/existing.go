package setup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/systemd"
)

const nodeUnit = "syncem.service"
const systemUnitDir = "/etc/systemd/system"

func (r Runner) configureExisting(ctx context.Context, f form, o options, s service) error {
	if err := s.load(); err != nil {
		return err
	}
	if err := s.privateConfigDir(); err != nil {
		return err
	}
	if s.configured == "host" && s.env.hasLegacyLogin() {
		if err := s.env.removeLegacyLogin(); err != nil {
			return err
		}
		f.say("removedLegacyLogin", s.env.path)
	}
	role := "host"
	if s.configured == "join" {
		role = "member"
	} else {
		s.configured = "host"
	}
	f.say("detected", f.text(role), s.scope, s.address())
	if o.root == "" && o.port == "" {
		return s.restart(ctx, f)
	}
	o.role = s.configured
	return r.configureNode(ctx, f, o, s)
}

// RemoveLegacyLogin returns the path of the file it changed, or an empty path if no cleanup was needed.
func RemoveLegacyLogin(scope, home, confDir string) (string, error) {
	s := service{scope: scope, home: home, confDir: confDir}
	s.setFilePaths()
	if err := s.env.read(); err != nil {
		return "", err
	}
	if !s.env.hasLegacyLogin() {
		return "", nil
	}
	if err := s.loadRole(); err != nil || s.configured != "host" {
		return "", err
	}
	if err := s.env.removeLegacyLogin(); err != nil {
		return "", err
	}
	return s.env.path, nil
}

func (r Runner) existingScope(f form, requested string) (string, error) {
	if runtime.GOOS != "linux" {
		return "", nil
	}
	home := r.Home
	underSudo := os.Geteuid() == 0 && r.SudoUser != "" && r.SudoUser != "root"
	if underSudo {
		u, err := user.Lookup(r.SudoUser)
		if err != nil {
			return "", err
		}
		home = u.HomeDir
	}
	scope := ""
	for _, candidate := range []struct{ scope, dir string }{
		{"user", userUnitDir(home)}, {"system", systemUnitDir},
	} {
		_, err := os.Stat(filepath.Join(candidate.dir, nodeUnit))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if scope != "" {
			return "", f.err("bothScopes")
		}
		scope = candidate.scope
	}
	if scope == "system" && os.Geteuid() != 0 {
		return "", f.err("needRoot")
	}
	if scope != "" && requested != "" && requested != scope {
		return "", f.err("otherScope", scope)
	}
	if scope == "user" && underSudo {
		return "", f.err("needUser", r.SudoUser)
	}
	return scope, nil
}

func userUnitDir(home string) string {
	return filepath.Join(home, ".config", "systemd", "user")
}

func (s service) privateConfigDir() error {
	if err := os.MkdirAll(s.confDir, 0o700); err != nil {
		return err
	}
	info, err := os.Lstat(s.confDir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s must be a directory, not a symbolic link", s.confDir)
	}
	return os.Chmod(s.confDir, 0o700)
}

func (s service) restart(ctx context.Context, f form) error {
	out, err := systemd.Run(ctx, s.scope, "show", "-p", "ActiveState", "--", nodeUnit)
	if err != nil {
		return err
	}
	switch systemd.Property(out, "ActiveState") {
	case "inactive", "failed":
		f.say("notRunning")
		return nil
	}
	if _, err := systemd.Run(ctx, s.scope, "try-restart", "--", nodeUnit); err != nil {
		return err
	}
	return s.confirmVersion(ctx, f)
}

func (s service) confirmVersion(ctx context.Context, f form) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if err := systemd.WaitHealthy(ctx, s.scope, nodeUnit, s.version); err != nil {
		return fmt.Errorf("%w; %s", err, s.journal())
	}
	f.say("runningVersion", s.version)
	return nil
}
