package update

import (
	"io"

	"github.com/Thanhbinh1905/syncem/internal/release"
)

type Options struct {
	Binary, Installed, Home  string
	UserRecord, SystemRecord string
	Source                   release.Source
	Check, Rollback          bool
	Confirm                  func() error
	Output                   io.Writer
}
