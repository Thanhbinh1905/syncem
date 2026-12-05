package tailnet

import (
	"encoding/json"
	"testing"
)

func TestMatch(t *testing.T) {
	var sc serveConfig
	raw := `{"TCP":{"443":{"HTTPS":true},"8443":{"HTTPS":true}},"Web":{"pc.tail.ts.net:443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:5000"}}},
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

func TestMatchPrefersFunnel(t *testing.T) {
	var sc serveConfig
	raw := `{"TCP":{"443":{"HTTPS":true},"8443":{"HTTPS":true},"10000":{"HTTPS":true}},"Web":{"pc.ts.net:443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:5000"}}},
	"pc.ts.net:10000":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:5000"}}},
	"pc.ts.net:8443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:5000"}}}},
	"AllowFunnel":{"pc.ts.net:8443":true,"pc.ts.net:10000":true}}`
	if err := json.Unmarshal([]byte(raw), &sc); err != nil {
		t.Fatal(err)
	}
	want := Serve{URL: "https://pc.ts.net:8443", Funnel: true}
	for range 20 {
		if got := match(sc, "pc.ts.net", "5000"); got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	}
}

func TestMatchSkipsHTTPListener(t *testing.T) {
	var sc serveConfig
	raw := `{"TCP":{"80":{"HTTP":true},"443":{"HTTPS":true}},"Web":{
	"pc.ts.net:80":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:5000"}}},
	"pc.ts.net:443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:5000"}}}}}`
	if err := json.Unmarshal([]byte(raw), &sc); err != nil {
		t.Fatal(err)
	}
	if got, want := match(sc, "pc.ts.net", "5000"), (Serve{URL: "https://pc.ts.net"}); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
