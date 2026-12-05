package tailnet

import (
	"encoding/json"
	"testing"
)

func TestMatch(t *testing.T) {
	var sc serveConfig
	raw := `{"Web":{"pc.tail.ts.net:443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:5000"}}},
	"pc.tail.ts.net:8443":{"Handlers":{"/":{"Proxy":"http://localhost:6000"}}}},
	"AllowFunnel":{"pc.tail.ts.net:8443":true}}`
	if err := json.Unmarshal([]byte(raw), &sc); err != nil {
		t.Fatal(err)
	}
	cases := map[string]Serve{
		"5000": {URL: "https://pc.tail.ts.net"},
		"6000": {URL: "https://pc.tail.ts.net:8443", Funnel: true},
		"7000": {},
	}
	for port, want := range cases {
		if got := match(sc, "PC.tail.ts.net", port); got != want {
			t.Errorf("port %s: %+v, want %+v", port, got, want)
		}
	}
	if got := match(sc, "other.ts.net", "5000"); got != (Serve{}) {
		t.Errorf("other host matched: %+v", got)
	}
}
