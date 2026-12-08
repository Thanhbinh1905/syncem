package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestUpdateHelp(t *testing.T) {
	var out bytes.Buffer
	if err := runUpdate(context.Background(), []string{"--help"}, nil, &out, false); err != nil {
		t.Fatal(err)
	}
	for _, flag := range []string{"--check", "--yes", "--rollback"} {
		if !strings.Contains(out.String(), flag) {
			t.Errorf("help missing %s: %s", flag, &out)
		}
	}
}
