package release

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
)

// Disposable release tests set this with -ldflags, not a runtime override.
var releasesURL = "https://github.com/Thanhbinh1905/syncem/releases"

type Source struct {
	client *http.Client
	base   string
	key    string
}

func NewSource(client *http.Client, base, key string) Source {
	return Source{client: client, base: base, key: key}
}

func Official(client *http.Client) Source {
	return NewSource(client, releasesURL, PublicKey())
}

var stableTag = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func Stable(tag string) bool { return len(tag) <= 64 && stableTag.MatchString(tag) }

func Newer(candidate, installed string) bool {
	if !Stable(candidate) || !Stable(installed) {
		return false
	}
	parts := strings.Split(candidate, ".")
	for i, old := range strings.Split(installed, ".") {
		next := parts[i]
		if len(next) != len(old) {
			return len(next) > len(old)
		}
		if next != old {
			return next > old
		}
	}
	return false
}

func (s Source) Latest(ctx context.Context) (Manifest, error) {
	if s.key == "UNCONFIGURED" {
		return Manifest{}, fmt.Errorf("no pinned release key in this build")
	}
	resp, err := s.get(ctx, s.base+"/latest")
	if err != nil {
		return Manifest{}, err
	}
	_ = resp.Body.Close()
	tag, ok := strings.CutPrefix(resp.Request.URL.String(), s.base+"/tag/")
	if !ok || !Stable(tag) {
		return Manifest{}, fmt.Errorf("invalid latest release tag: %s", resp.Request.URL)
	}
	data, err := s.read(ctx, tag, "manifest.json", 64<<10)
	if err != nil {
		return Manifest{}, err
	}
	sig, err := s.read(ctx, tag, "manifest.json.minisig", 4<<10)
	if err != nil {
		return Manifest{}, err
	}
	return verifyManifest(data, sig, tag, s.key)
}

func (s Source) Archive(ctx context.Context, tag string, asset Asset) (io.ReadCloser, error) {
	resp, err := s.get(ctx, s.base+"/download/"+tag+"/"+asset.Name)
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}

func (s Source) read(ctx context.Context, tag, name string, limit int64) ([]byte, error) {
	resp, err := s.get(ctx, s.base+"/download/"+tag+"/"+name)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("%s exceeds %d bytes", name, limit)
	}
	return b, nil
}

func (s Source) get(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch release: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("fetch %s: %s", url, resp.Status)
	}
	return resp, nil
}
