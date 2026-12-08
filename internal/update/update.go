package update

import (
	"io"

	"github.com/Thanhbinh1905/syncem/internal/release"
)

type Options struct {
	Binary, Installed        string
	UserRecord, SystemRecord string
	Source                   release.Source
	Check, Rollback          bool
	Confirm                  func() error
	Output                   io.Writer
}
