package update

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/health"
)

type serviceManager interface {
	active(context.Context, install) ([]string, error)
	restart(ctx context.Context, scope string, units []string, action string) error
	wait(ctx context.Context, scope string, units []string, version string) error
}

type systemd struct{}

func (systemd) active(ctx context.Context, i install) ([]string, error) {
	var active []string
	for _, unit := range i.Units {
		out, err := systemctl(ctx, i.Scope, "show", "-p", "ActiveState", "-p", "ExecStart", "--", unit)
		if err != nil {
			return nil, err
		}
		if property(out, "ActiveState") != "active" {
			continue
		}
		start := property(out, "ExecStart")
		path, ok := strings.CutPrefix(start, "{ path=")
		path, _, _ = strings.Cut(path, " ; ")
		if !ok || path != i.Binary {
			return nil, fmt.Errorf("active unit %s does not start %s", unit, i.Binary)
		}
		active = append(active, unit)
	}
	return active, nil
}

func (systemd) restart(ctx context.Context, scope string, units []string, action string) error {
	if len(units) == 0 {
		return nil
	}
	_, err := systemctl(ctx, scope, append([]string{action, "--"}, units...)...)
	return err
}

func (systemd) wait(ctx context.Context, scope string, units []string, version string) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	for _, unit := range units {
		for {
			err := probe(ctx, scope, unit, version)
			if err == nil {
				break
			}
			select {
			case <-ctx.Done():
				return fmt.Errorf("%s health check failed: %w", unit, err)
			case <-time.After(250 * time.Millisecond):
			}
		}
	}
	return nil
}

func probe(ctx context.Context, scope, unit, version string) error {
	out, err := systemctl(ctx, scope, "show", "-p", "ActiveState", "-p", "MainPID", "--", unit)
	if err != nil {
		return err
	}
	pid, _ := strconv.Atoi(property(out, "MainPID"))
	if property(out, "ActiveState") != "active" || pid <= 0 {
		return fmt.Errorf("unit is not running")
	}
	probeCtx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	return health.Check(probeCtx, pid, version)
}

func property(out, key string) string {
	for line := range strings.SplitSeq(out, "\n") {
		if value, ok := strings.CutPrefix(line, key+"="); ok {
			return value
		}
	}
	return ""
}

func systemctl(ctx context.Context, scope string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "systemctl", append([]string{"--" + scope, "--no-ask-password"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("systemctl --%s %s: %w: %s", scope, args[0], err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}
