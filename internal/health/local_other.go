//go:build !linux

package health

import "log/slog"

func StartLocal(string, *slog.Logger) func() { return func() {} }
