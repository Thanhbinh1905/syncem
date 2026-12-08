package release

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strings"

	"aead.dev/minisign"
)

// The release workflow sets publicKey from scripts/install.sh using -ldflags.
var publicKey = "UNCONFIGURED"

func PublicKey() string { return publicKey }

type Manifest struct {
	Version string  `json:"version"`
	Assets  []Asset `json:"assets"`
}

type Asset struct {
	Name   string `json:"name"`
	OS     string `json:"os"`
	Arch   string `json:"arch"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// VerifyManifest authenticates the manifest bytes and binds them to the selected release tag.
func VerifyManifest(data, sig []byte, version string) (Manifest, error) {
	return verifyManifest(data, sig, version, PublicKey())
}

func verifyManifest(data, sig []byte, version, publicKey string) (Manifest, error) {
	var key minisign.PublicKey
	if err := key.UnmarshalText([]byte(publicKey)); err != nil {
		return Manifest{}, fmt.Errorf("invalid pinned release key: %w", err)
	}
	if !minisign.Verify(key, data, sig) {
		return Manifest{}, fmt.Errorf("release manifest signature verification failed")
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, fmt.Errorf("read release manifest: %w", err)
	}
	if version == "" || m.Version != version {
		return Manifest{}, fmt.Errorf("release manifest version %q does not match %q", m.Version, version)
	}
	if len(m.Assets) == 0 {
		return Manifest{}, fmt.Errorf("release manifest has no assets")
	}
	seen := make(map[string]bool, len(m.Assets))
	for _, a := range m.Assets {
		if a.OS == "" || a.Arch == "" || strings.ContainsAny(a.OS+a.Arch, `/\_`) || a.Name != "syncem_"+a.OS+"_"+a.Arch+".tar.gz" {
			return Manifest{}, fmt.Errorf("invalid release asset name %q", a.Name)
		}
		if seen[a.Name] {
			return Manifest{}, fmt.Errorf("duplicate release asset %q", a.Name)
		}
		seen[a.Name] = true
		if a.Size <= 0 || a.Size == math.MaxInt64 {
			return Manifest{}, fmt.Errorf("invalid release asset size for %q", a.Name)
		}
		if digest, err := hex.DecodeString(a.SHA256); err != nil || len(digest) != sha256.Size || strings.ToLower(a.SHA256) != a.SHA256 {
			return Manifest{}, fmt.Errorf("invalid release asset SHA-256 for %q", a.Name)
		}
	}
	return m, nil
}

func (m Manifest) Asset(os, arch string) (Asset, error) {
	for _, asset := range m.Assets {
		if asset.OS == os && asset.Arch == arch {
			return asset, nil
		}
	}
	return Asset{}, fmt.Errorf("release %s has no archive for %s/%s", m.Version, os, arch)
}

// VerifyArchive consumes an archive and checks it against authenticated asset metadata.
func (a Asset) VerifyArchive(r io.Reader) error {
	hash := sha256.New()
	n, err := io.CopyN(hash, r, a.Size+1)
	if err != nil && err != io.EOF {
		return fmt.Errorf("read release archive: %w", err)
	}
	if n != a.Size {
		return fmt.Errorf("release archive size mismatch")
	}
	if hex.EncodeToString(hash.Sum(nil)) != a.SHA256 {
		return fmt.Errorf("release archive SHA-256 mismatch")
	}
	return nil
}
