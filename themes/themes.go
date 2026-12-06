// Package themes holds the themes shipped inside syncem, and the starter theme
// for authors in template/.
package themes

import (
	"embed"
	"fmt"
	"io/fs"

	"github.com/Thanhbinh1905/syncem/internal/theme"
)

//go:embed notebook pixel-paper arcade
var embedded embed.FS

// IDs of the built-in themes, in the order the picker shows them.
var IDs = []string{"notebook", "pixel-paper", "arcade"}

// Builtins checks and returns the built-in themes.
func Builtins() ([]theme.Builtin, error) {
	var out []theme.Builtin
	for _, id := range IDs {
		sub, err := fs.Sub(embedded, id)
		if err != nil {
			return nil, err
		}
		b, err := theme.LoadFS(sub)
		if err != nil {
			return nil, fmt.Errorf("built-in theme %s: %w", id, err)
		}
		out = append(out, theme.Builtin{ID: id, Bundle: b})
	}
	return out, nil
}
