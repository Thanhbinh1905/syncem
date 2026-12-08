package update

import (
	"context"
	"fmt"
	"strings"
	"time"

	sd "github.com/Thanhbinh1905/syncem/internal/systemd"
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
		out, err := sd.Run(ctx, i.Scope, "show", "-p", "ActiveState", "-p", "ExecStart", "--", unit)
		if err != nil {
			return nil, err
		}
		if sd.Property(out, "ActiveState") != "active" {
			continue
		}
		start := sd.Property(out, "ExecStart")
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
	_, err := sd.Run(ctx, scope, append([]string{action, "--"}, units...)...)
	return err
}

func (systemd) wait(ctx context.Context, scope string, units []string, version string) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	for _, unit := range units {
		if err := sd.WaitHealthy(ctx, scope, unit, version); err != nil {
			return err
		}
	}
	return nil
}
