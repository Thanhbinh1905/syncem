package web

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var catalogReference = regexp.MustCompile(`(?:i18n\("([^"]+)"(?:\s*,[^)]*)?\)|\.T "([^"]+)"|__MSG_([^_]+)__)`)
var pluralReference = regexp.MustCompile(`(?:Plural|i18nCount)\("([^"]+)"`)
var goCallKey = regexp.MustCompile(`(?:web\.)?T\([^,\n()]+,\s*"([^"]+)"`)
var goMessageKey = regexp.MustCompile(`"(errors|auth|manage)\.([A-Za-z][A-Za-z0-9.]*)"`)
var vietnameseSource = regexp.MustCompile(`[\x{00C0}-\x{024F}\x{1EA0}-\x{1EF9}]`)

func TestLanguageCatalogKeysMatch(t *testing.T) {
	for key := range catalogs["vi"] {
		if !regexp.MustCompile(`^[a-z][a-zA-Z0-9-]*(?:\.[a-z][a-zA-Z0-9-]*)+$`).MatchString(key) || regexp.MustCompile(`(?:^|\.)extra[0-9]+(?:\.|$)`).MatchString(key) {
			t.Errorf("catalog key %q is not semantic and namespaced", key)
		}
	}
	for lang, messages := range catalogs {
		for key := range catalogs[defaultLanguage] {
			if _, ok := messages[key]; !ok {
				t.Errorf("%s catalog is missing key %q", lang, key)
			}
		}
		for key := range messages {
			if _, ok := catalogs[defaultLanguage][key]; !ok {
				t.Errorf("%s catalog has key %q that English lacks", lang, key)
			}
		}
	}

	for _, path := range []string{"ui/index.js", "ui/manage.js", "ui/access.js", "ui/theme.js", "ui/paths.js", "ui/handoff.js", "ui/auth.js", "auth.html", "ui/index.html", "ui/manage.html", "ui/handoff.html", "../internal/auth/handler.go", "../internal/manage/handler.go", "../internal/manage/themes.go", "../internal/server/server.go", "../internal/transport/transport.go"} {
		var source []byte
		var err error
		if filepath.Ext(path) == ".go" {
			source, err = os.ReadFile(path)
		} else {
			source, err = embedded.ReadFile(path)
		}
		if err != nil {
			t.Fatal(err)
		}
		counted := map[string]bool{}
		for _, match := range pluralReference.FindAllSubmatch(source, -1) {
			key := string(match[1])
			counted[key] = true
			for _, form := range []string{".one", ".other"} {
				for lang, messages := range catalogs {
					if _, ok := messages[key+form]; !ok {
						t.Errorf("%s counts with %q, but the %s catalog lacks %q", path, key, lang, key+form)
					}
				}
			}
		}
		for _, match := range catalogReference.FindAllSubmatch(source, -1) {
			key := string(match[1])
			if key == "" {
				key = string(match[2])
			}
			if key == "" {
				key = string(match[3])
			}
			if _, ok := catalogs["vi"][key]; !ok {
				t.Errorf("%s references missing Vietnamese catalog key %q", path, key)
			}
			if _, ok := catalogs["en"][key]; !ok {
				t.Errorf("%s references missing English catalog key %q", path, key)
			}
		}
		if filepath.Ext(path) != ".go" || path == "web.go" {
			continue
		}
		for _, match := range goMessageKey.FindAllSubmatch(source, -1) {
			key := string(match[1]) + "." + string(match[2])
			if counted[key] {
				continue
			}
			if _, ok := catalogs["vi"][key]; !ok {
				t.Errorf("%s references missing Vietnamese catalog key %q", path, key)
			}
			if _, ok := catalogs["en"][key]; !ok {
				t.Errorf("%s references missing English catalog key %q", path, key)
			}
		}
		for _, match := range goCallKey.FindAllSubmatch(source, -1) {
			key := string(match[1])
			if _, ok := catalogs["vi"][key]; !ok {
				t.Errorf("%s references missing Vietnamese catalog key %q", path, key)
			}
			if _, ok := catalogs["en"][key]; !ok {
				t.Errorf("%s references missing English catalog key %q", path, key)
			}
		}
	}
}

func TestAddDeviceCopyClarifiesAddressesAndNextStep(t *testing.T) {
	source, err := embedded.ReadFile("ui/manage.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{
		"ui.the-new-device-connects-to-the-control-device-at-these",
		"ui.other-address-if-any",
		"ui.address-hint-same-network-not-new-device",
		"ui.install-on-new-device-with-join-code",
	} {
		if !strings.Contains(string(source), key) {
			t.Errorf("Add device flow does not use %q", key)
		}
		for _, lang := range []string{"vi", "en"} {
			if _, ok := catalogs[lang][key]; !ok {
				t.Errorf("%s catalog is missing %q", lang, key)
			}
		}
	}
	for lang, entries := range map[string]map[string]string{
		"vi": {
			"ui.the-new-device-connects-to-the-control-device-at-these": "C\u00e1c \u0111\u1ecba ch\u1ec9 d\u01b0\u1edbi \u0111\u00e2y thu\u1ed9c v\u1ec1 {name}",
			"ui.other-address-if-any":                                   "{name}",
			"ui.address-hint-same-network-not-new-device":               "V\u00ed d\u1ee5 \u0111\u1ecba ch\u1ec9 m\u1ea1ng n\u1ed9i b\u1ed9 n\u1ebfu hai m\u00e1y c\u00f9ng m\u1ea1ng. Kh\u00f4ng nh\u1eadp \u0111\u1ecba ch\u1ec9 c\u1ee7a m\u00e1y m\u1edbi",
			"ui.install-on-new-device-with-join-code":                   "ch\u1ea1y l\u1ec7nh c\u00e0i \u0111\u1eb7t b\u00ean d\u01b0\u1edbi",
		},
		"en": {
			"ui.the-new-device-connects-to-the-control-device-at-these": "addresses below belong to {name}",
			"ui.other-address-if-any":                                   "{name}",
			"ui.address-hint-same-network-not-new-device":               "For example, its LAN address if both devices share a network. Not the new device's address.",
			"ui.install-on-new-device-with-join-code":                   "run the install command below",
		},
	} {
		for key, phrase := range entries {
			if !strings.Contains(catalogs[lang][key], phrase) {
				t.Errorf("%s catalog entry %q is missing %q", lang, key, phrase)
			}
		}
	}
	for _, field := range []string{`copyRow(i18n("join.link"), res.url)`, `copyBox(res.install_command, i18n("ui.install-command"))`} {
		if !strings.Contains(string(source), field) {
			t.Fatalf("join code view is missing %s", field)
		}
	}
}

func TestAddDeviceRelayHintLinksToRelaySettings(t *testing.T) {
	manage, err := embedded.ReadFile("ui/manage.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{
		"ui.no-tailscale-devices-can-connect-through-a-relay",
		"ui.set-up-a-relay",
		"#access-relay",
		"!addrs.some((a) => a.kind === \"relay\")",
	} {
		if !strings.Contains(string(manage), part) {
			t.Errorf("Add device relay guidance is missing %q", part)
		}
	}
	access, err := embedded.ReadFile("ui/access.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(access), `id="access-relay"`) {
		t.Fatal("Add device relay guidance links to a missing target")
	}
	for lang, want := range map[string]string{
		"vi": "M\u00e1y kh\u00f4ng c\u00f3 Tailscale c\u00f3 th\u1ec3 k\u1ebft n\u1ed1i qua relay.",
		"en": "Devices without Tailscale can connect through a relay.",
	} {
		if catalogs[lang]["ui.no-tailscale-devices-can-connect-through-a-relay"] != want {
			t.Errorf("%s relay guidance is %q, want %q", lang, catalogs[lang]["ui.no-tailscale-devices-can-connect-through-a-relay"], want)
		}
	}
}

func TestOpenNodesTitleUsesCatalog(t *testing.T) {
	source, err := embedded.ReadFile("ui/index.js")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(source), "Xem ") {
		t.Fatal("openNodes contains hard-coded Vietnamese text")
	}
}

func TestTranslationsStayOutOfMarkupNames(t *testing.T) {
	invalid := regexp.MustCompile(`data-\$\{i18n|(?:class|id|name)=["'][^"']*\$\{i18n|(?:href|src)=["'][^"']*\$\{i18n|querySelector(?:All)?\([^)]*i18n[^)]*\)`)
	for _, path := range []string{"ui/index.js", "ui/manage.js", "ui/access.js", "ui/theme.js", "ui/paths.js", "ui/handoff.js", "ui/auth.js"} {
		source, err := embedded.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if match := invalid.Find(source); match != nil {
			t.Errorf("%s contains a translation in an attribute name, URL or selector: %s", path, match)
		}
	}
}

func TestVietnameseUIStringsLiveOnlyInCatalog(t *testing.T) {
	for _, path := range []string{".", "../internal/auth", "../internal/manage", "../internal/server", "../internal/transport"} {
		err := filepath.WalkDir(path, func(name string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			ext := filepath.Ext(name)
			if ext != ".js" && ext != ".html" && ext != ".go" {
				return nil
			}
			b, err := os.ReadFile(name)
			if err != nil {
				return err
			}
			if loc := vietnameseSource.FindIndex(b); loc != nil {
				line := 1
				for _, c := range b[:loc[0]] {
					if c == '\n' {
						line++
					}
				}
				t.Errorf("Vietnamese UI source outside catalogs: %s:%d", name, line)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestCatalogParametersStaySeparateFromTranslation(t *testing.T) {
	if got := T("en", Plural("errors.rateLimit", 42), 42); got != "Too many attempts. Try again in 42 seconds." {
		t.Fatalf("T() = %q", got)
	}
}

func TestRelayExplainerIsAccessibleAndThemed(t *testing.T) {
	manage, err := embedded.ReadFile("ui/manage.js")
	if err != nil {
		t.Fatal(err)
	}
	access, err := embedded.ReadFile("ui/access.js")
	if err != nil {
		t.Fatal(err)
	}
	for source, parts := range map[string][]string{
		string(manage): {"relayInfoSheet(", "RelayInstall.box(domain)", `<svg class="relay-art`},
		string(access): {`id="relay-info"`, `aria-haspopup="dialog"`, `aria-label="${i18n("manage.relay.info.title")}"`,
			"curl -fsSL https://raw.githubusercontent.com/Thanhbinh1905/syncem/main/scripts/install.sh | sudo sh -s -- --relay "},
	} {
		for _, part := range parts {
			if !strings.Contains(source, part) {
				t.Errorf("relay explainer is missing %q", part)
			}
		}
	}
	if strings.Contains(string(manage)+string(access), "<code>syncem relay</code>") {
		t.Fatal("relay instructions still show the bare command")
	}
	for lang, entries := range map[string]map[string]string{
		"vi": {
			"manage.relay.info.need":      "Tailscale",
			"manage.relay.info.vps":       "443",
			"manage.relay.info.dns":       "DNS",
			"manage.relay.info.step2":     "m\u00e3 gh\u00e9p n\u1ed1i",
			"manage.relay.info.private":   "gi\u1ea3i m\u00e3",
			"manage.relay.art.seesDomain": "t\u00ean mi\u1ec1n",
		},
		"en": {
			"manage.relay.info.need":      "Tailscale",
			"manage.relay.info.vps":       "port 443",
			"manage.relay.info.dns":       "DNS",
			"manage.relay.info.step2":     "pairing code",
			"manage.relay.info.private":   "without decrypting",
			"manage.relay.art.seesDomain": "domain",
		},
	} {
		for key, phrase := range entries {
			if !strings.Contains(catalogs[lang][key], phrase) {
				t.Errorf("%s catalog entry %q is missing %q", lang, key, phrase)
			}
		}
	}
	css, err := embedded.ReadFile("ui/manage.css")
	if err != nil {
		t.Fatal(err)
	}
	rules := regexp.MustCompile(`(?m)^\.relay-[^{]*\{[^}]*\}`).FindAll(css, -1)
	if len(rules) == 0 {
		t.Fatal("manage.css has no .relay-art rules")
	}
	fixed := regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b|rgba?\(\d`)
	for _, rule := range rules {
		if m := fixed.Find(rule); m != nil {
			t.Errorf("relay explainer rule uses a fixed color %s instead of a theme token: %s", m, rule)
		}
	}
}

func TestCountMessagesHaveOneAndOther(t *testing.T) {
	if got := T("en", Plural("errors.rateLimit", 1), 1); got != "Too many attempts. Try again in 1 second." {
		t.Fatalf("T() = %q", got)
	}
	for lang, messages := range catalogs {
		for key := range messages {
			if base, ok := strings.CutSuffix(key, ".one"); ok {
				if _, ok := messages[base+".other"]; !ok {
					t.Errorf("%s: %s has no %s.other", lang, key, base)
				}
			}
		}
	}
}
