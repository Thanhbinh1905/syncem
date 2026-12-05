package files

import (
	"archive/zip"
	"context"
	"io"
	"io/fs"
	"path"
	"strings"
)

// Already-compressed formats are stored as is: deflating them costs CPU and saves nothing.
var storedExt = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true, ".avif": true, ".heic": true, ".heif": true,
	".mp4": true, ".mov": true, ".m4v": true, ".webm": true, ".mkv": true, ".mp3": true, ".m4a": true, ".aac": true,
	".ogg": true, ".opus": true, ".flac": true, ".zip": true, ".gz": true, ".tgz": true, ".xz": true, ".zst": true,
	".7z": true, ".rar": true, ".bz2": true, ".pdf": true, ".docx": true, ".xlsx": true, ".pptx": true,
}

// Zip streams a directory tree as a zip archive.
func (s *Service) Zip(ctx context.Context, rel string, w io.Writer) error {
	zw := zip.NewWriter(w)
	fsys := s.root.FS()
	err := fs.WalkDir(fsys, rel, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if p == rel || strings.HasPrefix(d.Name(), tempPrefix) {
			return nil
		}
		name := strings.TrimPrefix(p, rel+"/")
		if rel == "." {
			name = p
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		hdr, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		hdr.Name = name
		if d.IsDir() {
			hdr.Name += "/"
			_, err := zw.CreateHeader(hdr)
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		hdr.Method = zip.Deflate
		if storedExt[strings.ToLower(path.Ext(name))] {
			hdr.Method = zip.Store
		}
		dst, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		f, err := fsys.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.Copy(dst, f)
		return err
	})
	if err != nil {
		return wrap(err)
	}
	return zw.Close()
}
