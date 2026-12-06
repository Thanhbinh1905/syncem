package theme

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"errors"
	"testing"
)

type entry struct {
	name string
	body []byte
	kind byte
	link string
	size int64
}

func tarGz(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Mode: 0o644, Typeflag: e.kind, Linkname: e.link, Size: int64(len(e.body))}
		if e.kind == tar.TypeXGlobalHeader {
			h = &tar.Header{Typeflag: tar.TypeXGlobalHeader, PAXRecords: map[string]string{"comment": "abc"}}
		}
		if e.kind == 0 {
			h.Typeflag = tar.TypeReg
		}
		if e.size > 0 {
			h.Size = e.size
		}
		if h.Typeflag != tar.TypeReg {
			h.Size = 0
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			body := e.body
			if e.size > 0 {
				body = make([]byte, e.size)
			}
			if _, err := tw.Write(body); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := errors.Join(tw.Close(), gz.Close()); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func githubTheme(extra ...entry) []entry {
	out := []entry{{name: "pax_global_header", kind: tar.TypeXGlobalHeader}, {name: "repo-abc/", kind: tar.TypeDir}}
	for p, b := range validFiles() {
		out = append(out, entry{name: "repo-abc/" + p, body: b})
	}
	return append(out, extra...)
}

func TestReadArchiveGitHub(t *testing.T) {
	files, err := ReadArchive(bytes.NewReader(tarGz(t, githubTheme()...)), true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewBundle(files); err != nil {
		t.Fatal(err)
	}
}

func TestReadArchiveRejects(t *testing.T) {
	random := make([]byte, MaxArchiveSize+1024)
	rand.Read(random)
	cases := map[string]struct {
		archive []byte
		code    string
	}{
		"parent path":     {tarGz(t, githubTheme(entry{name: "repo-abc/../../etc/x.png", body: pngBytes})...), CodePath},
		"absolute path":   {tarGz(t, githubTheme(entry{name: "/etc/x.png", body: pngBytes})...), CodePath},
		"dot segment":     {tarGz(t, githubTheme(entry{name: "repo-abc/./x.png", body: pngBytes})...), CodePath},
		"backslash":       {tarGz(t, githubTheme(entry{name: `repo-abc/..\x.png`, body: pngBytes})...), CodePath},
		"symlink":         {tarGz(t, githubTheme(entry{name: "repo-abc/x.png", kind: tar.TypeSymlink, link: "/etc/passwd"})...), CodeArchive},
		"hard link":       {tarGz(t, githubTheme(entry{name: "repo-abc/x.png", kind: tar.TypeLink, link: "repo-abc/theme.css"})...), CodeArchive},
		"device":          {tarGz(t, githubTheme(entry{name: "repo-abc/x", kind: tar.TypeChar})...), CodeArchive},
		"two top folders": {tarGz(t, githubTheme(entry{name: "other/x.png", body: pngBytes})...), CodeArchive},
		"big kept file":   {tarGz(t, githubTheme(entry{name: "repo-abc/big.png", size: MaxFileSize + 1})...), CodeTooLarge},
		"gzip bomb":       {tarGz(t, githubTheme(entry{name: "repo-abc/a.bin", size: maxUnpacked - MaxFileSize}, entry{name: "repo-abc/b.bin", size: MaxFileSize * 2})...), CodeTooLarge},
		"oversized":       {tarGz(t, githubTheme(entry{name: "repo-abc/noise.bin", body: random})...), CodeTooLarge},
		"not gzip":        {[]byte("PK\x03\x04 a zip file"), CodeArchive},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := ReadArchive(bytes.NewReader(c.archive), true)
			var e *Error
			if !errors.As(err, &e) || e.Code != c.code {
				t.Fatalf("err = %v, want code %s", err, c.code)
			}
		})
	}
}
