package themes

import "testing"

func TestBuiltinsLoad(t *testing.T) {
	b, err := Builtins()
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != len(IDs) {
		t.Fatalf("%d built-in themes, want %d", len(b), len(IDs))
	}
}
