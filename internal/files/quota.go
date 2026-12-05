package files

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"strings"
	"sync"
	"time"
)

// ErrQuota means a write would exceed the folder's quota.
var ErrQuota = errors.New("the folder's quota is full")

const usageTTL = 30 * time.Second

type usageEntry struct {
	bytes int64
	at    time.Time
}

// usage caches folder sizes, so a run of uploads does not walk the folder each time.
type usage struct {
	mu    sync.Mutex
	m     map[string]usageEntry
	locks map[string]*quotaLock
}

type quotaLock struct {
	sync.Mutex
	users int
}

// LockQuota serializes writes into one quota folder, from measuring the room
// left until the write is done, so two uploads cannot both take the same room.
// It returns the unlock function.
func (s *Service) LockQuota(folder string) func() {
	s.usage.mu.Lock()
	if s.usage.locks == nil {
		s.usage.locks = map[string]*quotaLock{}
	}
	l := s.usage.locks[folder]
	if l == nil {
		l = &quotaLock{}
		s.usage.locks[folder] = l
	}
	l.users++
	s.usage.mu.Unlock()
	l.Lock()
	return func() {
		l.Unlock()
		s.usage.mu.Lock()
		if l.users--; l.users == 0 {
			delete(s.usage.locks, folder)
		}
		s.usage.mu.Unlock()
	}
}

// Usage is the total size of the files under rel.
func (s *Service) Usage(ctx context.Context, rel string) (int64, error) {
	s.usage.mu.Lock()
	if e, ok := s.usage.m[rel]; ok && time.Since(e.at) < usageTTL {
		s.usage.mu.Unlock()
		return e.bytes, nil
	}
	s.usage.mu.Unlock()
	var total int64
	err := fs.WalkDir(s.root.FS(), rel, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if d.Type().IsRegular() {
			if info, err := d.Info(); err == nil {
				total += info.Size()
			}
		}
		return nil
	})
	if err != nil {
		return 0, wrap(err)
	}
	s.usage.mu.Lock()
	if s.usage.m == nil {
		s.usage.m = map[string]usageEntry{}
	}
	s.usage.m[rel] = usageEntry{bytes: total, at: time.Now()}
	s.usage.mu.Unlock()
	return total, nil
}

// changed forgets cached sizes of every folder holding rel.
func (s *Service) changed(rel string) {
	s.usage.mu.Lock()
	defer s.usage.mu.Unlock()
	for k := range s.usage.m {
		if k == "." || rel == k || strings.HasPrefix(rel, k+"/") {
			delete(s.usage.m, k)
		}
	}
}

// limitReader fails with ErrQuota once more than n bytes are read.
type limitReader struct {
	r io.Reader
	n int64
}

func (l *limitReader) Read(p []byte) (int, error) {
	n, err := l.r.Read(p)
	l.n -= int64(n)
	if l.n < 0 {
		return n, ErrQuota
	}
	return n, err
}

// LimitQuota wraps r so that reading past room bytes fails with ErrQuota.
func LimitQuota(r io.Reader, room int64) io.Reader {
	if room < 0 {
		room = 0
	}
	return &limitReader{r: r, n: room}
}
