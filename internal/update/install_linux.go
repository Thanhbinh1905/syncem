package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

const systemBinary = "/usr/local/bin/syncem"

const reinstall = "download scripts/install.sh from the latest release tag, then run: sh install.sh --user (use the original install flags; omit --join for an existing member)"

type install struct {
	Binary  string   `json:"binary_path"`
	Scope   string   `json:"scope"`
	Units   []string `json:"units"`
	Version string   `json:"version"`
	path    string
	info    os.FileInfo
}

func locate(ctx context.Context, opts Options) (install, error) {
	binary := filepath.Clean(opts.Binary)
	resolved, err := filepath.EvalSymlinks(binary)
	if err != nil {
		return install{}, fmt.Errorf("resolve executable: %w", err)
	}
	paths := []string{binary}
	if resolved != binary {
		paths = append(paths, resolved)
	}
	if cmd := packageUpgrade(ctx, paths...); cmd != "" {
		return install{}, fmt.Errorf("this executable is package-managed; run: %s", cmd)
	}
	scope, path, uid := "user", opts.UserRecord, uint32(os.Geteuid())
	if resolved == systemBinary {
		if uid != 0 {
			return install{}, fmt.Errorf("a system install needs root; run: sudo %s update", systemBinary)
		}
		scope, path = "system", opts.SystemRecord
	}
	if binary != resolved || !filepath.IsAbs(path) {
		return install{}, fmt.Errorf("no usable installation record for %s; %s", binary, reinstall)
	}
	got, err := readInstall(path, binary, scope, uid)
	if err != nil {
		command := reinstall
		if scope == "system" {
			command = strings.Replace(command, "sh install.sh --user", "sudo sh install.sh --system", 1)
		}
		return install{}, fmt.Errorf("cannot use installation record %s: %w; %s", path, err, command)
	}
	return got, nil
}

func readInstall(path, binary, scope string, uid uint32) (install, error) {
	for _, dir := range []string{filepath.Dir(path), filepath.Dir(binary)} {
		if err := trustedDir(dir, scope, uid); err != nil {
			return install{}, err
		}
	}
	info, err := protectedFile(path, uid)
	if err != nil {
		return install{}, err
	}
	if info.Mode().Perm()&0o077 != 0 {
		return install{}, fmt.Errorf("%s must be owner-only", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return install{}, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 8193))
	if err != nil {
		return install{}, err
	}
	var i install
	if len(data) > 8192 || json.Unmarshal(data, &i) != nil || i.Scope != scope || i.Binary != binary || i.Version == "" || i.Units == nil {
		return install{}, fmt.Errorf("record does not describe this executable and scope")
	}
	var seen []string
	for _, unit := range i.Units {
		if (unit != "syncem.service" && (scope != "system" || unit != "syncem-relay.service")) || slices.Contains(seen, unit) {
			return install{}, fmt.Errorf("unexpected recorded unit %q", unit)
		}
		seen = append(seen, unit)
	}
	i.path = path
	i.info, err = protectedFile(binary, uid)
	return i, err
}

func trustedDir(dir, scope string, uid uint32) error {
	chain := []string{dir}
	for d := dir; d != "/"; {
		d = filepath.Dir(d)
		chain = append(chain, d)
	}
	private := false
	for _, d := range slices.Backward(chain) {
		info, err := os.Lstat(d)
		if err != nil {
			return err
		}
		owner := info.Sys().(*syscall.Stat_t).Uid
		mode := info.Mode()
		stickyParent := scope == "user" && d != dir && owner == 0 && mode&os.ModeSticky != 0
		if !mode.IsDir() || (owner != uid && (d == dir || owner != 0)) ||
			(mode.Perm()&0o022 != 0 && (d == dir || !private) && !stickyParent) {
			return fmt.Errorf("%s is not a trusted directory", d)
		}
		if scope == "user" && owner == uid && mode.Perm()&0o077 == 0 {
			private = true
		}
	}
	return nil
}

func protectedFile(path string, uid uint32) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	mode := info.Mode()
	if info.Sys().(*syscall.Stat_t).Uid != uid || !mode.IsRegular() || mode.Perm()&0o022 != 0 || mode&(os.ModeSetuid|os.ModeSetgid) != 0 {
		return nil, fmt.Errorf("%s is not owned and protected by the install owner", path)
	}
	return info, nil
}

func packageUpgrade(ctx context.Context, paths ...string) string {
	for _, path := range paths {
		switch {
		case strings.HasPrefix(path, "/nix/store/"):
			return "nix profile upgrade syncem (or update the system's Nix configuration)"
		case strings.Contains(path, "/Cellar/syncem/"):
			return "brew upgrade syncem"
		case path == "/snap/bin/syncem" || strings.HasPrefix(path, "/snap/syncem/"):
			return "sudo snap refresh syncem"
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	for _, manager := range []struct {
		binary  string
		query   []string
		command string
	}{
		{"/usr/bin/dpkg-query", []string{"-S"}, "sudo apt install --only-upgrade syncem"},
		{"/usr/bin/rpm", []string{"-qf"}, "sudo dnf upgrade syncem"},
		{"/usr/bin/pacman", []string{"-Qo"}, "sudo pacman -Syu syncem"},
		{"/sbin/apk", []string{"info", "--who-owns"}, "sudo apk upgrade syncem"},
	} {
		for _, path := range paths {
			if cmd := exec.CommandContext(ctx, manager.binary, append(slices.Clone(manager.query), path)...); cmd.Run() == nil {
				return manager.command
			}
		}
	}
	return ""
}

func checkUnchanged(i install) error {
	current, err := os.Lstat(i.Binary)
	if err != nil {
		return err
	}
	if !os.SameFile(i.info, current) {
		return errors.New("installed binary changed; run syncem update again")
	}
	return nil
}
