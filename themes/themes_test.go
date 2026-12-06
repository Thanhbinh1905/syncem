package themes

import (
	"os"
	"testing"

	"github.com/Thanhbinh1905/syncem/internal/theme"
)

func TestBuiltinsLoad(t *testing.T) {
	b, err := Builtins()
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != len(IDs) {
		t.Fatalf("%d built-in themes, want %d", len(b), len(IDs))
	}
}

func TestTemplateLoads(t *testing.T) {
	b, err := theme.LoadFS(os.DirFS("template"))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := b.Files["README.md"]; ok {
		t.Fatal("the guide was kept as a theme file")
	}
}
