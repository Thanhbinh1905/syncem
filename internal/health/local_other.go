//go:build !linux

package health

import (
	"context"
	"errors"
	"log/slog"
)

func StartLocal(string, *slog.Logger) func() { return func() {} }

func Check(context.Context, int, string) error {
	return errors.New("local service health requires Linux")
}
