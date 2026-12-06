package theme

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"io"
	"maps"
	"path"
	"slices"
	"strings"
)

const (
	maxUnpacked = 64 << 20
	maxEntries  = 5000
)

// ReadArchive reads a gzipped tar of a theme. github strips the one top folder
// that GitHub archives put everything under. Links, absolute paths and ".."
// fail the archive instead of being skipped.
func ReadArchive(r io.Reader, github bool) (map[string][]byte, error) {
	counted := &countReader{r: r}
	gz, err := gzip.NewReader(io.LimitReader(counted, MaxArchiveSize+1))
	if err != nil {
		return nil, fail(CodeArchive, "", "not a gzipped tar archive")
	}
	tr := tar.NewReader(gz)
	files := map[string][]byte{}
	top := ""
	unpacked, entries := int64(0), 0
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if counted.n > MaxArchiveSize {
			return nil, fail(CodeTooLarge, "", "the archive is over %d MiB", MaxArchiveSize>>20)
		}
		if err != nil {
			return nil, fail(CodeArchive, "", "broken archive: %s", err.Error())
		}
		if entries++; entries > maxEntries {
			return nil, fail(CodeTooMany, "", "the archive holds over %d entries", maxEntries)
		}
		switch h.Typeflag {
		case tar.TypeXGlobalHeader, tar.TypeDir:
			continue
		case tar.TypeReg:
		case tar.TypeSymlink, tar.TypeLink:
			return nil, fail(CodeArchive, h.Name, "links are not allowed in a theme")
		default:
			return nil, fail(CodeArchive, h.Name, "only plain files are allowed in a theme")
		}
		name, err := entryName(h.Name)
		if err != nil {
			return nil, err
		}
		if github {
			first, rest, ok := strings.Cut(name, "/")
			if !ok || (top != "" && first != top) {
				return nil, fail(CodeArchive, h.Name, "the archive must hold one top folder")
			}
			top, name = first, rest
		}
		unpacked += h.Size
		if unpacked > maxUnpacked {
			return nil, fail(CodeTooLarge, "", "the archive unpacks to over %d MiB", maxUnpacked>>20)
		}
		ext := strings.ToLower(path.Ext(name))
		if h.Size > MaxFileSize {
			if kept(name, ext) {
				return nil, fail(CodeTooLarge, name, "a file may be at most %d MiB", MaxFileSize>>20)
			}
			files[name] = nil
			continue
		}
		b, err := io.ReadAll(io.LimitReader(tr, MaxFileSize+1))
		if err != nil {
			return nil, fail(CodeArchive, name, "broken archive: %s", err.Error())
		}
		files[name] = b
	}
	if counted.n > MaxArchiveSize {
		return nil, fail(CodeTooLarge, "", "the archive is over %d MiB", MaxArchiveSize>>20)
	}
	return files, nil
}

func entryName(raw string) (string, error) {
	name := strings.TrimSuffix(raw, "/")
	if name == "" || strings.HasPrefix(name, "/") || strings.ContainsAny(name, "\\\x00") ||
		path.Clean(name) != name || slices.Contains(strings.Split(name, "/"), "..") {
		return "", fail(CodePath, raw, "the archive holds a path outside the theme")
	}
	return name, nil
}

type countReader struct {
	r io.Reader
	n int64
}

func (c *countReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// WriteArchive writes the bundle as a gzipped tar, the form nodes pass themes
// to each other in and keep them on disk.
func (b *Bundle) WriteArchive(w io.Writer) error {
	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	for _, p := range slices.Sorted(maps.Keys(b.Files)) {
		if err := tw.WriteHeader(&tar.Header{Name: p, Mode: 0o644, Size: int64(len(b.Files[p])), Typeflag: tar.TypeReg, Format: tar.FormatPAX}); err != nil {
			return err
		}
		if _, err := tw.Write(b.Files[p]); err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}
