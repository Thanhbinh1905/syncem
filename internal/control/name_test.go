package control

import (
	"strings"
	"testing"
)

func TestSanitizeNodeName(t *testing.T) {
	for input, want := range map[string]string{
		"StackWatch_Lab.example":       "stackwatch-lab-example",
		"--HELLO--":                    "hello",
		"...":                          "node",
		"--" + strings.Repeat("A", 70): strings.Repeat("a", 63),
	} {
		if got := SanitizeNodeName(input); got != want {
			t.Errorf("SanitizeNodeName(%q) = %q, want %q", input, got, want)
		}
	}
}
