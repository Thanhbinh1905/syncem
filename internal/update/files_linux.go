package update

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/Thanhbinh1905/syncem/internal/release"
)

const maxArtifactSize = 128 << 20

func lock(i install) (*os.File, error) {
	path := i.Binary + ".update.lock"
	fd, err := unix.Open(path, unix.O_CREAT|unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open update lock: %w", err)
	}
	f := os.NewFile(uintptr(fd), path)
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil || st.Mode&unix.S_IFMT != unix.S_IFREG || st.Uid != uint32(os.Geteuid()) || st.Mode&0o077 != 0 || st.Nlink != 1 {
		_ = f.Close()
		return nil, fmt.Errorf("update lock is not an owner-only regular file: %s", path)
	}
	if err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("could not take update lock: %w", err)
	}
	return f, nil
}

func download(ctx context.Context, source release.Source, tag string, asset release.Asset, stage string) error {
	if asset.Size > maxArtifactSize {
		return fmt.Errorf("release archive exceeds %d bytes", maxArtifactSize)
	}
	body, err := source.Archive(ctx, tag, asset)
	if err != nil {
		return err
	}
	defer body.Close()
	archive, err := os.Create(filepath.Join(stage, "archive.tar.gz"))
	if err != nil {
		return err
	}
	defer archive.Close()
	if err := asset.VerifyArchive(io.TeeReader(body, archive)); err != nil {
		return err
	}
	if _, err := archive.Seek(0, io.SeekStart); err != nil {
		return err
	}
	gz, err := gzip.NewReader(archive)
	if err != nil {
		return err
	}
	defer func() { _ = gz.Close() }()
	r := tar.NewReader(io.LimitReader(gz, maxArtifactSize))
	for {
		h, err := r.Next()
		if err == io.EOF {
			return errors.New("archive has no syncem binary")
		}
		if err != nil {
			return err
		}
		if h.Name != "syncem" && h.Name != "./syncem" {
			continue
		}
		if h.Typeflag != tar.TypeReg || h.Size <= 0 || h.Size > maxArtifactSize {
			return errors.New("invalid syncem binary in archive")
		}
		return writeSynced(filepath.Join(stage, "syncem"), r, 0o755)
	}
}

func writeSynced(path string, r io.Reader, mode os.FileMode) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := io.Copy(f, r); err != nil {
		return err
	}
	if err := f.Chmod(mode); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	return f.Close()
}

func copyBinary(src, dest string, mode os.FileMode) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	return writeSynced(dest, f, mode)
}

func binaryVersion(ctx context.Context, path string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "version")
	cmd.Env = []string{"SYNCEM_CONFIG=" + filepath.Join(filepath.Dir(path), "no-client-config")}
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("read staged binary version: %w", err)
	}
	version, ok := strings.CutPrefix(strings.TrimSpace(string(out)), "syncem ")
	if !ok || !release.Stable(version) {
		return "", fmt.Errorf("invalid staged binary version %q", out)
	}
	return version, nil
}

func syncDir(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}

func (i install) saveVersion(version string) (bool, error) {
	i.Version = version
	data, err := json.Marshal(i)
	if err != nil {
		return false, err
	}
	dir := filepath.Dir(i.path)
	stage, err := os.MkdirTemp(dir, ".syncem-install-")
	if err != nil {
		return false, err
	}
	defer func() { _ = os.RemoveAll(stage) }()
	file := filepath.Join(stage, "install.json")
	if err := writeSynced(file, strings.NewReader(string(data)+"\n"), 0o600); err != nil {
		return false, err
	}
	if err := os.Rename(file, i.path); err != nil {
		return false, err
	}
	return true, syncDir(dir)
}
