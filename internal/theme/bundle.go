// Package theme reads, checks, stores and serves syncem themes: a manifest, one
// stylesheet, fonts, images and a preview picture, and never any script.
package theme

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// SchemaVersion is the manifest format this syncem reads.
const SchemaVersion = 1

// Limits on what a theme may hold.
const (
	MaxFileSize    = 2 << 20
	MaxTotalSize   = 8 << 20
	MaxFiles       = 300
	MaxArchiveSize = 16 << 20
)

// Fixed file names.
const (
	ManifestFile   = "theme.json"
	StylesheetFile = "theme.css"
	PreviewFile    = "preview.png"
)

var (
	fontTypes   = []string{".woff2", ".woff", ".ttf", ".otf"}
	imageTypes  = []string{".svg", ".png", ".jpg", ".jpeg", ".gif", ".webp"}
	scriptTypes = []string{".js", ".mjs", ".cjs", ".jsx", ".html", ".htm", ".xhtml", ".xht", ".shtml", ".wasm"}
	safePath    = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]*(/[A-Za-z0-9_-][A-Za-z0-9._-]*)*$`)
	hexColor    = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

// Manifest is theme.json.
type Manifest struct {
	Schema      int               `json:"schema"`
	Name        string            `json:"name"`
	Author      string            `json:"author,omitempty"`
	Version     string            `json:"version,omitempty"`
	Description string            `json:"description,omitempty"`
	ColorScheme string            `json:"color_scheme,omitempty"`
	ThemeColor  string            `json:"theme_color,omitempty"`
	Icons       map[string]string `json:"icons,omitempty"`
}

// Bundle is a checked theme: only the files syncem serves, and their hash.
type Bundle struct {
	Manifest Manifest
	Files    map[string][]byte
	Hash     string
}

// LoadFS reads and checks a theme folder.
func LoadFS(fsys fs.FS) (*Bundle, error) {
	files := map[string][]byte{}
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(fsys, p)
		files[p] = b
		return err
	})
	if err != nil {
		return nil, err
	}
	return NewBundle(files)
}

// NewBundle checks a theme given as its files by slash-separated path. The
// theme sits at the root, or in the one top folder that holds a theme.json.
// Files syncem has no use for (a README, a LICENSE, CI config, anything
// outside that folder) are dropped; a script anywhere fails the theme.
func NewBundle(all map[string][]byte) (*Bundle, error) {
	files := map[string][]byte{}
	total := 0
	root := themeRoot(all)
	for _, full := range slices.Sorted(maps.Keys(all)) {
		ext := strings.ToLower(path.Ext(full))
		if slices.Contains(scriptTypes, ext) {
			return nil, fail(CodeScript, full, "themes may not contain scripts or HTML")
		}
		p, inside := strings.CutPrefix(full, root)
		if !inside || !kept(p, ext) {
			continue
		}
		if !safePath.MatchString(p) {
			return nil, fail(CodePath, p, "use only letters, digits, '.', '_' and '-' in file names")
		}
		if len(all[full]) > MaxFileSize {
			return nil, fail(CodeTooLarge, p, "a file may be at most %d MiB", MaxFileSize>>20)
		}
		total += len(all[full])
		files[p] = all[full]
	}
	if total > MaxTotalSize {
		return nil, fail(CodeTooLarge, "", "a theme may be at most %d MiB", MaxTotalSize>>20)
	}
	if len(files) > MaxFiles {
		return nil, fail(CodeTooMany, "", "a theme may hold at most %d files", MaxFiles)
	}
	for _, f := range []string{ManifestFile, StylesheetFile, PreviewFile} {
		if _, ok := files[f]; !ok {
			return nil, fail(CodeMissingFile, f, "every theme needs %s at its root", f)
		}
	}
	m, err := parseManifest(files[ManifestFile])
	if err != nil {
		return nil, err
	}
	for p, b := range files {
		if err := checkAsset(p, b); err != nil {
			return nil, err
		}
	}
	for _, slot := range slices.Sorted(maps.Keys(m.Icons)) {
		p := m.Icons[slot]
		if !slices.Contains(IconSlots, slot) {
			return nil, fail(CodeIcon, ManifestFile, "%q is not an icon slot", slot)
		}
		if !safePath.MatchString(p) {
			return nil, fail(CodePath, ManifestFile, "icon %q: %q is not a relative path inside the theme", slot, p)
		}
		if _, ok := files[p]; !ok {
			return nil, fail(CodeMissingFile, p, "icon %q points to a file that is not in the theme", slot)
		}
		if !slices.Contains(imageTypes, strings.ToLower(path.Ext(p))) {
			return nil, fail(CodeIcon, p, "icon %q must be an SVG, PNG, JPEG, GIF or WebP file", slot)
		}
	}
	if _, err := CheckCSS(StylesheetFile, files[StylesheetFile], func(p string) bool { _, ok := files[p]; return ok }); err != nil {
		return nil, err
	}
	return &Bundle{Manifest: m, Files: files, Hash: hashFiles(files)}, nil
}

// themeRoot is "" when theme.json is at the root, otherwise "dir/" for the
// only top folder holding one.
func themeRoot(all map[string][]byte) string {
	if _, ok := all[ManifestFile]; ok {
		return ""
	}
	var roots []string
	for p := range all {
		if dir, rest, ok := strings.Cut(p, "/"); ok && rest == ManifestFile {
			roots = append(roots, dir+"/")
		}
	}
	if len(roots) != 1 {
		return ""
	}
	return roots[0]
}

func kept(p, ext string) bool {
	if p == ManifestFile || p == StylesheetFile {
		return true
	}
	for _, seg := range strings.Split(p, "/") {
		if strings.HasPrefix(seg, ".") {
			return false
		}
	}
	return slices.Contains(fontTypes, ext) || slices.Contains(imageTypes, ext)
}

func parseManifest(b []byte) (Manifest, error) {
	var m Manifest
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return m, fail(CodeManifest, ManifestFile, "%s", err.Error())
	}
	if m.Schema != SchemaVersion {
		return m, fail(CodeSchema, ManifestFile, "schema must be %d; this syncem does not read schema %d", SchemaVersion, m.Schema)
	}
	m.Name = strings.TrimSpace(m.Name)
	for _, f := range []struct {
		name, value string
		min, max    int
	}{{"name", m.Name, 1, 40}, {"author", m.Author, 0, 60}, {"version", m.Version, 0, 32}, {"description", m.Description, 0, 240}} {
		if n := utf8.RuneCountInString(f.value); n < f.min || n > f.max || hasControl(f.value) {
			return m, fail(CodeManifest, ManifestFile, "%s must be %d to %d characters on one line", f.name, f.min, f.max)
		}
	}
	switch m.ColorScheme {
	case "":
		m.ColorScheme = "light"
	case "light", "dark":
	default:
		return m, fail(CodeManifest, ManifestFile, `color_scheme must be "light" or "dark"`)
	}
	switch {
	case m.ThemeColor == "" && m.ColorScheme == "dark":
		m.ThemeColor = "#000000"
	case m.ThemeColor == "":
		m.ThemeColor = "#ffffff"
	case !hexColor.MatchString(m.ThemeColor):
		return m, fail(CodeManifest, ManifestFile, "theme_color must look like #1d2b53")
	}
	return m, nil
}

func checkAsset(p string, b []byte) error {
	ext := strings.ToLower(path.Ext(p))
	switch {
	case ext == ".svg":
		return checkSVG(p, b)
	case slices.Contains(imageTypes, ext):
		if !imageMagic(ext, b) {
			return fail(CodeImage, p, "the file is not a %s image", strings.ToUpper(ext[1:]))
		}
	case slices.Contains(fontTypes, ext):
		if !fontMagic(ext, b) {
			return fail(CodeFileType, p, "the file is not a %s font", strings.ToUpper(ext[1:]))
		}
	}
	return nil
}

func imageMagic(ext string, b []byte) bool {
	switch ext {
	case ".png":
		return bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n"))
	case ".jpg", ".jpeg":
		return bytes.HasPrefix(b, []byte{0xff, 0xd8, 0xff})
	case ".gif":
		return bytes.HasPrefix(b, []byte("GIF87a")) || bytes.HasPrefix(b, []byte("GIF89a"))
	case ".webp":
		return len(b) >= 12 && bytes.HasPrefix(b, []byte("RIFF")) && string(b[8:12]) == "WEBP"
	}
	return false
}

func fontMagic(ext string, b []byte) bool {
	switch ext {
	case ".woff2":
		return bytes.HasPrefix(b, []byte("wOF2"))
	case ".woff":
		return bytes.HasPrefix(b, []byte("wOFF"))
	default:
		return bytes.HasPrefix(b, []byte{0, 1, 0, 0}) || bytes.HasPrefix(b, []byte("OTTO")) || bytes.HasPrefix(b, []byte("true"))
	}
}

func hashFiles(files map[string][]byte) string {
	h := sha256.New()
	for _, p := range slices.Sorted(maps.Keys(files)) {
		fmt.Fprintf(h, "%s\x00%d\x00", p, len(files[p]))
		h.Write(files[p])
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// Stylesheet is theme.css followed by the rules that put the manifest's icons
// in their slots.
func (b *Bundle) Stylesheet() []byte {
	var out bytes.Buffer
	out.Write(b.Files[StylesheetFile])
	if len(b.Manifest.Icons) > 0 {
		out.WriteString("\n/* icons from theme.json */\n")
	}
	for _, slot := range slices.Sorted(maps.Keys(b.Manifest.Icons)) {
		fmt.Fprintf(&out, "[data-icon=%q]{background:url(%q) center/contain no-repeat}[data-icon=%q]>*{display:none}\n", slot, b.Manifest.Icons[slot], slot)
	}
	return out.Bytes()
}
