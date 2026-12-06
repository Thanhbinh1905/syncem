package theme

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

var (
	pngBytes   = append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 32)...)
	woff2Bytes = append([]byte("wOF2"), make([]byte, 32)...)
	iconSVG    = []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 12 12"><path d="M1 1h10v10H1z" fill="#1d2b53"/></svg>`)
)

func validFiles() map[string][]byte {
	return map[string][]byte{
		"theme.json":        []byte(`{"schema": 1, "name": "Test", "author": "me", "version": "1.0", "color_scheme": "dark", "theme_color": "#112233", "icons": {"dir": "icons/dir.svg"}}`),
		"theme.css":         []byte(`@font-face { font-family: T; src: url(fonts/t.woff2) format("woff2"); } body { font-family: T; }`),
		"preview.png":       pngBytes,
		"fonts/t.woff2":     woff2Bytes,
		"icons/dir.svg":     iconSVG,
		"README.md":         []byte("# readme"),
		"LICENSE":           []byte("MIT"),
		".github/ci.yml":    []byte("on: push"),
		"notes/unused.webp": []byte("RIFF\x00\x00\x00\x00WEBPVP8 "),
	}
}

func TestNewBundleKeepsThemeFiles(t *testing.T) {
	b, err := NewBundle(validFiles())
	if err != nil {
		t.Fatal(err)
	}
	if b.Manifest.Name != "Test" || b.Manifest.ColorScheme != "dark" || b.Manifest.ThemeColor != "#112233" {
		t.Fatalf("manifest = %+v", b.Manifest)
	}
	for _, f := range []string{"theme.json", "theme.css", "preview.png", "fonts/t.woff2", "icons/dir.svg", "notes/unused.webp"} {
		if _, ok := b.Files[f]; !ok {
			t.Errorf("%s was dropped", f)
		}
	}
	for _, f := range []string{"README.md", "LICENSE", ".github/ci.yml"} {
		if _, ok := b.Files[f]; ok {
			t.Errorf("%s was kept", f)
		}
	}
	again, _ := NewBundle(validFiles())
	if len(b.Hash) != 16 || b.Hash != again.Hash {
		t.Fatalf("hash %q is not stable (%q)", b.Hash, again.Hash)
	}
	css := string(b.Stylesheet())
	if !strings.HasPrefix(css, string(validFiles()["theme.css"])) || !strings.Contains(css, `[data-icon="dir"]{background:url("icons/dir.svg")`) {
		t.Fatalf("stylesheet = %s", css)
	}
}

func TestNewBundleDefaults(t *testing.T) {
	files := validFiles()
	files["theme.json"] = []byte(`{"schema": 1, "name": "Plain"}`)
	b, err := NewBundle(files)
	if err != nil {
		t.Fatal(err)
	}
	if b.Manifest.ColorScheme != "light" || b.Manifest.ThemeColor != "#ffffff" {
		t.Fatalf("manifest = %+v", b.Manifest)
	}
}

func TestNewBundleRejects(t *testing.T) {
	cases := map[string]struct {
		edit func(map[string][]byte)
		code string
	}{
		"no manifest":   {func(f map[string][]byte) { delete(f, "theme.json") }, CodeMissingFile},
		"no stylesheet": {func(f map[string][]byte) { delete(f, "theme.css") }, CodeMissingFile},
		"no preview":    {func(f map[string][]byte) { delete(f, "preview.png") }, CodeMissingFile},
		"bad json":      {func(f map[string][]byte) { f["theme.json"] = []byte(`{"schema": 1,`) }, CodeManifest},
		"unknown field": {func(f map[string][]byte) { f["theme.json"] = []byte(`{"schema": 1, "name": "X", "script": "a.js"}`) }, CodeManifest},
		"future schema": {func(f map[string][]byte) { f["theme.json"] = []byte(`{"schema": 2, "name": "X"}`) }, CodeSchema},
		"no name":       {func(f map[string][]byte) { f["theme.json"] = []byte(`{"schema": 1, "name": " "}`) }, CodeManifest},
		"long name": {func(f map[string][]byte) {
			f["theme.json"] = []byte(`{"schema": 1, "name": "` + strings.Repeat("x", 41) + `"}`)
		}, CodeManifest},
		"bad color": {func(f map[string][]byte) {
			f["theme.json"] = []byte(`{"schema": 1, "name": "X", "theme_color": "red"}`)
		}, CodeManifest},
		"bad scheme": {func(f map[string][]byte) {
			f["theme.json"] = []byte(`{"schema": 1, "name": "X", "color_scheme": "blue"}`)
		}, CodeManifest},
		"javascript":  {func(f map[string][]byte) { f["js/app.js"] = []byte("alert(1)") }, CodeScript},
		"module":      {func(f map[string][]byte) { f["x.MJS"] = []byte("alert(1)") }, CodeScript},
		"html":        {func(f map[string][]byte) { f["demo.html"] = []byte("<script>alert(1)</script>") }, CodeScript},
		"svg script":  {func(f map[string][]byte) { f["icons/dir.svg"] = []byte(`<svg><script>alert(1)</script></svg>`) }, CodeSVG},
		"svg handler": {func(f map[string][]byte) { f["icons/dir.svg"] = []byte(`<svg onload="alert(1)"></svg>`) }, CodeSVG},
		"svg foreign": {func(f map[string][]byte) {
			f["icons/dir.svg"] = []byte(`<svg><foreignObject><p>x</p></foreignObject></svg>`)
		}, CodeSVG},
		"svg external": {func(f map[string][]byte) {
			f["icons/dir.svg"] = []byte(`<svg><image href="https://evil.example/x.png"/></svg>`)
		}, CodeSVG},
		"svg js href": {func(f map[string][]byte) {
			f["icons/dir.svg"] = []byte(`<svg><a xlink:href="javascript:alert(1)"><path/></a></svg>`)
		}, CodeSVG},
		"svg entity": {func(f map[string][]byte) {
			f["icons/dir.svg"] = []byte(`<!DOCTYPE svg [<!ENTITY x "y">]><svg>&x;</svg>`)
		}, CodeSVG},
		"svg style import": {func(f map[string][]byte) {
			f["icons/dir.svg"] = []byte(`<svg><style>@import url(https://evil.example/x.css);</style></svg>`)
		}, CodeSVG},
		"svg style url": {func(f map[string][]byte) {
			f["icons/dir.svg"] = []byte(`<svg><path style="fill:url(https://evil.example/#a)"/></svg>`)
		}, CodeSVG},
		"svg in metadata": {func(f map[string][]byte) {
			f["icons/dir.svg"] = []byte(`<svg><metadata><foreignObject><iframe xmlns="http://www.w3.org/1999/xhtml" src="https://evil.example/"/></foreignObject></metadata></svg>`)
		}, CodeSVG},
		"svg fill url": {func(f map[string][]byte) {
			f["icons/dir.svg"] = []byte(`<svg><path fill="url(https://evil.example/paint.svg#x)"/></svg>`)
		}, CodeSVG},
		"svg escaped url": {func(f map[string][]byte) {
			f["icons/dir.svg"] = []byte(`<svg><path stroke="u\72l(https://evil.example/#a)"/></svg>`)
		}, CodeSVG},
		"svg url elsewhere": {func(f map[string][]byte) {
			f["icons/dir.svg"] = []byte(`<svg><path stop-color="url(https://evil.example/#a)"/></svg>`)
		}, CodeSVG},
		"script outside the theme folder": {func(f map[string][]byte) { inFolder(f); f["tools/build.js"] = []byte("x") }, CodeScript},
		"two theme folders": {func(f map[string][]byte) {
			inFolder(f)
			f["other/theme.json"] = []byte(`{"schema": 1, "name": "X"}`)
		}, CodeMissingFile},
		"not svg":   {func(f map[string][]byte) { f["icons/dir.svg"] = []byte(`<html><body>x</body></html>`) }, CodeSVG},
		"fake png":  {func(f map[string][]byte) { f["preview.png"] = []byte("<script>alert(1)</script>") }, CodeImage},
		"fake font": {func(f map[string][]byte) { f["fonts/t.woff2"] = []byte("<script>alert(1)</script>") }, CodeFileType},
		"unknown icon slot": {func(f map[string][]byte) {
			f["theme.json"] = []byte(`{"schema": 1, "name": "X", "icons": {"dri": "icons/dir.svg"}}`)
		}, CodeIcon},
		"icon missing": {func(f map[string][]byte) {
			f["theme.json"] = []byte(`{"schema": 1, "name": "X", "icons": {"dir": "icons/none.svg"}}`)
		}, CodeMissingFile},
		"icon not image": {func(f map[string][]byte) {
			f["theme.json"] = []byte(`{"schema": 1, "name": "X", "icons": {"dir": "fonts/t.woff2"}}`)
		}, CodeIcon},
		"icon outside": {func(f map[string][]byte) {
			f["theme.json"] = []byte(`{"schema": 1, "name": "X", "icons": {"dir": "../x.svg"}}`)
		}, CodePath},
		"css external": {func(f map[string][]byte) {
			f["theme.css"] = []byte(`a { background: url(https://evil.example/x.png) }`)
		}, CodeCSSExternalURL},
		"css import": {func(f map[string][]byte) { f["theme.css"] = []byte(`@import "fonts/t.woff2";`) }, CodeCSSImport},
		"odd path":   {func(f map[string][]byte) { f["fonts/a b.woff2"] = woff2Bytes }, CodePath},
		"big file":   {func(f map[string][]byte) { f["preview.png"] = append(pngBytes, make([]byte, MaxFileSize)...) }, CodeTooLarge},
		"big total": {func(f map[string][]byte) {
			for i := range 5 {
				f["img/"+string(rune('a'+i))+".png"] = append(pngBytes, make([]byte, MaxFileSize-100)...)
			}
		}, CodeTooLarge},
		"many files": {func(f map[string][]byte) {
			for i := range MaxFiles {
				f["img/"+strings.Repeat("a", i+1)+".png"] = pngBytes
			}
		}, CodeTooMany},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			files := validFiles()
			c.edit(files)
			_, err := NewBundle(files)
			var e *Error
			if !errors.As(err, &e) || e.Code != c.code {
				t.Fatalf("err = %v, want code %s", err, c.code)
			}
		})
	}
}

// inFolder moves the theme into one top folder, as a repository may keep it.
func inFolder(f map[string][]byte) {
	for p, b := range validFiles() {
		delete(f, p)
		f["paper/"+p] = b
	}
}

func TestNewBundleFindsThemeInOneFolder(t *testing.T) {
	files := validFiles()
	inFolder(files)
	files["README.md"] = []byte("# readme")
	files["docs/shot.png"] = pngBytes
	b, err := NewBundle(files)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := NewBundle(validFiles())
	if b.Hash != want.Hash {
		t.Fatalf("files = %v, want the theme of the folder only", b.Files)
	}
}

func TestBundleKeepsSVGPaintInsideTheFile(t *testing.T) {
	files := validFiles()
	files["icons/dir.svg"] = []byte(`<svg xmlns="http://www.w3.org/2000/svg"><metadata><title>x</title></metadata><defs><linearGradient id="g"/></defs><path fill="url(#g)" stroke="url('#g')"/></svg>`)
	if _, err := NewBundle(files); err != nil {
		t.Fatal(err)
	}
}

func TestBundleTarRoundTrip(t *testing.T) {
	b, err := NewBundle(validFiles())
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := b.WriteArchive(&buf); err != nil {
		t.Fatal(err)
	}
	files, err := ReadArchive(&buf, false)
	if err != nil {
		t.Fatal(err)
	}
	back, err := NewBundle(files)
	if err != nil {
		t.Fatal(err)
	}
	if back.Hash != b.Hash {
		t.Fatalf("hash %s after a round trip, want %s", back.Hash, b.Hash)
	}
}
