package systemd

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/health"
)

func Run(ctx context.Context, scope string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "systemctl", append([]string{"--" + scope, "--no-ask-password"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("systemctl --%s %s: %w: %s", scope, args[0], err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

func Property(out, key string) string {
	for line := range strings.SplitSeq(out, "\n") {
		if value, ok := strings.CutPrefix(line, key+"="); ok {
			return value
		}
	}
	return ""
}

func WaitHealthy(ctx context.Context, scope, unit, version string) error {
	for {
		err := probe(ctx, scope, unit, version)
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%s health check failed: %w", unit, err)
		case <-time.After(250 * time.Millisecond):
		}
	}
}

func probe(ctx context.Context, scope, unit, version string) error {
	out, err := Run(ctx, scope, "show", "-p", "ActiveState", "-p", "MainPID", "--", unit)
	if err != nil {
		return err
	}
	pid, _ := strconv.Atoi(Property(out, "MainPID"))
	if Property(out, "ActiveState") != "active" || pid <= 0 {
		return fmt.Errorf("unit is not running")
	}
	probeCtx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	return health.Check(probeCtx, pid, version)
}
