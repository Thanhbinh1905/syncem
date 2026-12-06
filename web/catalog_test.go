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
var goCallKey = regexp.MustCompile(`(?:web\.)?T\([^,\n()]+,\s*"([^"]+)"`)
var goMessageKey = regexp.MustCompile(`"(errors|auth|manage)\.([A-Za-z][A-Za-z0-9.]*)"`)
var vietnameseSource = regexp.MustCompile(`[\x{00C0}-\x{024F}\x{1EA0}-\x{1EF9}]`)

func TestLanguageCatalogKeysMatch(t *testing.T) {
	for key := range catalogs["vi"] {
		if !regexp.MustCompile(`^[a-z][a-zA-Z0-9-]*(?:\.[a-z][a-zA-Z0-9-]*)+$`).MatchString(key) || regexp.MustCompile(`(?:^|\.)extra[0-9]+(?:\.|$)`).MatchString(key) {
			t.Errorf("catalog key %q is not semantic and namespaced", key)
		}
	}
	for key := range catalogs["vi"] {
		if _, ok := catalogs["en"][key]; !ok {
			t.Errorf("English catalog is missing key %q", key)
		}
	}
	for key := range catalogs["en"] {
		if _, ok := catalogs["vi"][key]; !ok {
			t.Errorf("Vietnamese catalog is missing key %q", key)
		}
	}

	for _, path := range []string{"ui/index.js", "ui/manage.js", "ui/theme.js", "ui/paths.js", "ui/handoff.js", "ui/auth.js", "auth.html", "ui/index.html", "ui/manage.html", "ui/handoff.html", "../internal/auth/handler.go", "../internal/manage/handler.go", "../internal/manage/themes.go", "../internal/server/server.go", "../internal/transport/transport.go"} {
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
	for _, path := range []string{"ui/index.js", "ui/manage.js", "ui/theme.js", "ui/paths.js", "ui/handoff.js", "ui/auth.js"} {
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
	if got := T("en", "errors.rateLimit", 42); got != "Too many attempts. Try again in 42 seconds." {
		t.Fatalf("T() = %q", got)
	}
}
