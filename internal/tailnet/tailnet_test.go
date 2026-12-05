package tailnet

import (
	"encoding/json"
	"testing"
)

func TestMatch(t *testing.T) {
	var sc serveConfig
	raw := `{"Web":{"pc.tail.ts.net:443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:5000"}}},
	"pc.tail.ts.net:8443":{"Handlers":{"/":{"Proxy":"http://localhost:6000"}}}}}`
	if err := json.Unmarshal([]byte(raw), &sc); err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{"5000": "https://pc.tail.ts.net", "6000": "https://pc.tail.ts.net:8443", "7000": ""}
	for port, want := range cases {
		if got := Match(sc.Web, "PC.tail.ts.net", port); got != want {
			t.Errorf("port %s: %q, want %q", port, got, want)
		}
	}
	if got := Match(sc.Web, "other.ts.net", "5000"); got != "" {
		t.Errorf("other host matched: %q", got)
	}
}
