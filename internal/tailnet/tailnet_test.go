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
		"5000": {URL: "https://pc.tail.ts.net", FunnelPort: "443"},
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
	want := Serve{URL: "https://pc.ts.net:8443", Funnel: true, Private: "https://pc.ts.net"}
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
	if got, want := match(sc, "pc.ts.net", "5000"), (Serve{URL: "https://pc.ts.net", FunnelPort: "443"}); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestFunnelPort(t *testing.T) {
	cases := map[string]struct{ raw, want string }{
		"served port holds only syncem":  {`{"TCP":{"8443":{"HTTPS":true}},"Web":{"pc.ts.net:8443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:5000"}}}}}`, "8443"},
		"served port has other paths":    {`{"TCP":{"443":{"HTTPS":true}},"Web":{"pc.ts.net:443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:5000"},"/grafana":{"Proxy":"http://127.0.0.1:3000"}}}}}`, "8443"},
		"served port unsupported":        {`{"TCP":{"9443":{"HTTPS":true},"443":{"HTTPS":true}},"Web":{"pc.ts.net:9443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:5000"}}}}}`, "8443"},
		"another port holds only syncem": {`{"TCP":{"443":{"HTTPS":true},"8443":{"HTTPS":true},"10000":{"HTTPS":true}},"Web":{"pc.ts.net:443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:5000"},"/x":{"Proxy":"http://127.0.0.1:1"}}},"pc.ts.net:8443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:5000"}}}}}`, "8443"},
		"foreground session holds a port": {`{"TCP":{"443":{"HTTPS":true}},"Web":{"pc.ts.net:443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:5000"},"/x":{"Proxy":"http://127.0.0.1:1"}}}},
			"Foreground":{"abc":{"TCP":{"8443":{"HTTPS":true}},"Web":{"pc.ts.net:8443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:9000"}}}}}}}`, "10000"},
		"foreground session serves syncem": {`{"Foreground":{"abc":{"TCP":{"443":{"HTTPS":true}},"Web":{"pc.ts.net:443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:5000"}}}}}}}`, "8443"},
		"no free Funnel port":              {`{"TCP":{"443":{"HTTPS":true},"8443":{"HTTPS":true},"10000":{"HTTPS":true}},"Web":{"pc.ts.net:443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:5000"},"/x":{"Proxy":"http://127.0.0.1:1"}}}}}`, ""},
	}
	for name, c := range cases {
		var sc serveConfig
		if err := json.Unmarshal([]byte(c.raw), &sc); err != nil {
			t.Fatal(err)
		}
		if got := match(sc, "pc.ts.net", "5000").FunnelPort; got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestMatchKeepsPrivateBesideFunnel(t *testing.T) {
	var sc serveConfig
	raw := `{"TCP":{"443":{"HTTPS":true},"8443":{"HTTPS":true}},"Web":{
	"pc.ts.net:443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:5000"},"/x":{"Proxy":"http://127.0.0.1:1"}}},
	"pc.ts.net:8443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:5000"}}}},
	"AllowFunnel":{"pc.ts.net:8443":true}}`
	if err := json.Unmarshal([]byte(raw), &sc); err != nil {
		t.Fatal(err)
	}
	want := Serve{URL: "https://pc.ts.net:8443", Funnel: true, Private: "https://pc.ts.net"}
	if got := match(sc, "pc.ts.net", "5000"); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestMatchMarksForegroundFunnel(t *testing.T) {
	var sc serveConfig
	raw := `{"Foreground":{"abc":{"TCP":{"443":{"HTTPS":true}},"Web":{"pc.ts.net:443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:5000"}}}},"AllowFunnel":{"pc.ts.net:443":true}}}}`
	if err := json.Unmarshal([]byte(raw), &sc); err != nil {
		t.Fatal(err)
	}
	want := Serve{URL: "https://pc.ts.net", Funnel: true, Foreground: true}
	if got := match(sc, "pc.ts.net", "5000"); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
