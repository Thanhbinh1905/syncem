//go:build !linux

package update

import (
	"context"
	"fmt"
)

func Run(context.Context, Options) error {
	return fmt.Errorf("self-update is only supported on Linux; use your package manager or download from https://github.com/Thanhbinh1905/syncem/releases")
}
