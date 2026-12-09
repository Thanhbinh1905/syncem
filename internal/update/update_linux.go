package update

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/release"
	"github.com/Thanhbinh1905/syncem/internal/setup"
)

func Run(ctx context.Context, opts Options) error {
	running, err := os.Stat("/proc/self/exe")
	if err != nil {
		return fmt.Errorf("identify running executable: %w", err)
	}
	return run(ctx, opts, running, systemd{})
}

func run(ctx context.Context, opts Options, running os.FileInfo, services serviceManager) error {
	i, err := locate(ctx, opts)
	if err != nil {
		return err
	}
	return runInstalled(ctx, opts, running, i, services)
}

func runInstalled(ctx context.Context, opts Options, running os.FileInfo, i install, services serviceManager) error {
	if !os.SameFile(running, i.info) {
		return errors.New("installed binary changed; run syncem update again")
	}
	fmt.Fprintf(opts.Output, "Installed: %s\nOwner:     %s (%s)\nUnits:     %s\n", opts.Installed, i.Scope, i.path, unitNames(i.Units))
	if opts.Rollback {
		return replace(ctx, opts, i, services, "", release.Asset{})
	}
	if i.Version != opts.Installed {
		fmt.Fprintf(opts.Output, "Install record lists %s; an earlier update may not have finished.\n", i.Version)
	}
	manifest, err := opts.Source.Latest(ctx)
	if err != nil {
		return err
	}
	asset, err := manifest.Asset(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return err
	}
	fmt.Fprintf(opts.Output, "Latest:    %s\n", manifest.Version)
	if opts.Check {
		active, err := services.active(ctx, i)
		if err != nil {
			return err
		}
		fmt.Fprintf(opts.Output, "Active:    %s\n", unitNames(active))
		return nil
	}
	if !release.Newer(manifest.Version, opts.Installed) {
		if !release.Stable(opts.Installed) && manifest.Version != opts.Installed {
			return fmt.Errorf("no newer release for installed version %q; %s", opts.Installed, reinstall)
		}
		if i.Version != opts.Installed {
			return errors.New("install record does not match the binary; run syncem update --rollback or rerun the installer")
		}
		f, err := lock(i)
		if err != nil {
			return err
		}
		defer f.Close()
		if err := checkUnchanged(i); err != nil {
			return err
		}
		if err := cleanLegacyLogin(opts, i); err != nil {
			return err
		}
		fmt.Fprintln(opts.Output, "No newer release.")
		return nil
	}
	if len(i.Units) != 0 {
		fmt.Fprintln(opts.Output, "Active units using this binary will restart.")
	}
	if err := opts.Confirm(); err != nil {
		return err
	}
	return replace(ctx, opts, i, services, manifest.Version, asset)
}

func unitNames(units []string) string {
	if len(units) == 0 {
		return "none"
	}
	return strings.Join(units, ", ")
}

func replace(ctx context.Context, opts Options, i install, services serviceManager, version string, asset release.Asset) error {
	f, err := lock(i)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := checkUnchanged(i); err != nil {
		return err
	}
	dir := filepath.Dir(i.Binary)
	stage, err := os.MkdirTemp(dir, ".syncem-update-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(stage) }()
	candidate := filepath.Join(stage, "syncem")
	if opts.Rollback {
		prev := i.Binary + ".previous"
		info, err := protectedFile(prev, uint32(os.Geteuid()))
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("no previous binary kept at %s", prev)
		}
		if err != nil {
			return err
		}
		if err := copyBinary(prev, candidate, info.Mode().Perm()); err != nil {
			return err
		}
	} else if err := download(ctx, opts.Source, version, asset, stage); err != nil {
		return fmt.Errorf("verify release archive: %w", err)
	}
	actual, err := binaryVersion(ctx, candidate)
	if err != nil {
		return err
	}
	if opts.Rollback {
		fmt.Fprintf(opts.Output, "Restore %s?\n", actual)
		if len(i.Units) > 0 {
			fmt.Fprintln(opts.Output, "Active units using this binary will restart.")
		}
		if err := opts.Confirm(); err != nil {
			return err
		}
	} else {
		if actual != version {
			return fmt.Errorf("archive contains %s, expected %s", actual, version)
		}
		if err := cleanLegacyLogin(opts, i); err != nil {
			return err
		}
	}
	return activate(ctx, opts, i, services, stage, actual)
}

func cleanLegacyLogin(opts Options, i install) error {
	path, err := setup.RemoveLegacyLogin(i.Scope, opts.Home, filepath.Dir(i.path))
	if err != nil {
		return fmt.Errorf("remove old login lines: %w", err)
	}
	if path != "" {
		fmt.Fprintf(opts.Output, "Removed old login lines from %s.\n", path)
	}
	return nil
}

func activate(ctx context.Context, opts Options, i install, services serviceManager, stage, version string) error {
	units, err := services.active(ctx, i)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := checkUnchanged(i); err != nil {
		return err
	}
	dir := filepath.Dir(i.Binary)
	old := filepath.Join(stage, "old")
	if err := copyBinary(i.Binary, old, i.info.Mode().Perm()); err != nil {
		return fmt.Errorf("keep previous binary: %w", err)
	}
	prev := i.Binary + ".previous"
	if !opts.Rollback {
		keep := filepath.Join(stage, "keep")
		if err := os.Link(old, keep); err != nil {
			return err
		}
		if err := os.Rename(keep, prev); err != nil {
			return err
		}
		if err := syncDir(dir); err != nil {
			return err
		}
	}
	if err := os.Rename(filepath.Join(stage, "syncem"), i.Binary); err != nil {
		return err
	}
	err = syncDir(dir)
	var restarted []string
	if err == nil && len(units) > 0 {
		restarted = units
		fmt.Fprintf(opts.Output, "Restarting %s; waiting for %s.\n", strings.Join(units, ", "), version)
		err = services.restart(ctx, i.Scope, units, "try-restart")
		if err == nil {
			err = services.wait(ctx, i.Scope, units, version)
		}
	}
	var recordChanged bool
	if err == nil {
		recordChanged, err = i.saveVersion(version)
	}
	if err != nil {
		recoverCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 50*time.Second)
		defer cancel()
		return recoverBinary(recoverCtx, i, old, err, recordChanged, opts.Installed, restarted, services)
	}
	if opts.Rollback {
		fmt.Fprintf(opts.Output, "Restored %s.\n", version)
	} else {
		fmt.Fprintf(opts.Output, "Installed %s. Previous binary: %s\n", version, prev)
	}
	return nil
}

func recoverBinary(ctx context.Context, i install, old string, cause error, recordChanged bool, oldVersion string, units []string, services serviceManager) error {
	if err := os.Rename(old, i.Binary); err != nil {
		return fmt.Errorf("update failed: %w; restore previous binary: %w", cause, err)
	}
	err := syncDir(filepath.Dir(i.Binary))
	if recordChanged {
		_, saveErr := i.saveVersion(i.Version)
		err = errors.Join(err, saveErr)
	}
	if len(units) > 0 {
		restartErr := services.restart(ctx, i.Scope, units, "restart")
		if restartErr == nil {
			restartErr = services.wait(ctx, i.Scope, units, oldVersion)
		}
		err = errors.Join(err, restartErr)
	}
	if err != nil {
		return fmt.Errorf("update failed: %w; recovery incomplete: %w", cause, err)
	}
	return fmt.Errorf("update failed: %w; restored %s", cause, oldVersion)
}
