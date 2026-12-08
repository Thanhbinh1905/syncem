package release

import (
	"strings"
	"testing"

	"aead.dev/minisign"
)

const assetJSON = `{"name":"syncem_linux_amd64.tar.gz","os":"linux","arch":"amd64","size":3,"sha256":"ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"}`
const manifestJSON = `{"version":"v1.2.3","assets":[` + assetJSON + `]}`

func TestVerifyManifest(t *testing.T) {
	key, private, err := minisign.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	data := []byte(manifestJSON)
	sig := minisign.Sign(private, data)
	for _, tt := range []struct {
		name, data, version string
		sig                 []byte
		wantErr             string
	}{
		{"valid", manifestJSON, "v1.2.3", sig, ""},
		{"tampered", manifestJSON + "\n", "v1.2.3", sig, "signature"},
		{"bad signature", manifestJSON, "v1.2.3", []byte("invalid"), "signature"},
		{"wrong version", manifestJSON, "v1.2.4", sig, "version"},
		{"bad digest", strings.Replace(manifestJSON, "ba7816", "ffffffGG", 1), "v1.2.3", nil, "SHA-256"},
		{"duplicate asset", strings.Replace(manifestJSON, assetJSON, assetJSON+","+assetJSON, 1), "v1.2.3", nil, "duplicate"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			signature := tt.sig
			if signature == nil {
				signature = minisign.Sign(private, []byte(tt.data))
			}
			m, err := verifyManifest([]byte(tt.data), signature, tt.version, key.String())
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("want %q error, got %v", tt.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			asset, err := m.Asset("linux", "amd64")
			if err != nil || asset.Name != "syncem_linux_amd64.tar.gz" {
				t.Fatalf("wrong asset: %+v, %v", asset, err)
			}
			if _, err := m.Asset("linux", "arm64"); err == nil {
				t.Fatal("accepted an unavailable platform")
			}
		})
	}
	if _, err := VerifyManifest(data, sig, "v1.2.3"); err == nil {
		t.Fatal("accepted a signature from an untrusted key")
	}
}

func TestVerifyArchive(t *testing.T) {
	asset := Asset{Size: 3, SHA256: "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"}
	for _, tt := range []struct{ name, data, wantErr string }{
		{"valid", "abc", ""},
		{"tampered", "abx", "SHA-256"},
		{"truncated", "ab", "size"},
		{"extended", "abcd", "size"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := asset.VerifyArchive(strings.NewReader(tt.data))
			if tt.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("want %q error, got %v", tt.wantErr, err)
			}
		})
	}
}
