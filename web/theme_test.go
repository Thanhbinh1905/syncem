package web

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

const previewPage = `<!DOCTYPE html>
<html data-theme="saved"><head>
<meta name="theme-color" content="#ffffff"><meta name="color-scheme" content="light">
<link rel="stylesheet" href="/css/saved" id="theme-css">
</head><body data-page="manage"><div class="toast" hidden></div>
<script>window.i18n = (k) => k;</script><script src="/theme.js"></script>
</body></html>`

// slowStyles serves /css/<name> as a stylesheet that sets --t to name, holding
// every name except "saved" until release(name).
type slowStyles struct {
	mu    sync.Mutex
	gates map[string]chan struct{}
}

func (s *slowStyles) gate(name string) chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gates[name] == nil {
		s.gates[name] = make(chan struct{})
	}
	return s.gates[name]
}

func (s *slowStyles) release(name string) { close(s.gate(name)) }

func (s *slowStyles) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/css/")
	if name != "saved" {
		select {
		case <-s.gate(name):
		case <-r.Context().Done():
			return
		}
	}
	w.Header().Set("Content-Type", "text/css")
	w.Header().Set("Cache-Control", "no-store")
	fmt.Fprintf(w, ":root { --t: %s; }", name)
}

func previewBrowser(t *testing.T) (context.Context, *slowStyles) {
	t.Helper()
	if _, err := exec.LookPath("google-chrome"); err != nil && os.Getenv("CI") == "" {
		t.Skip("no google-chrome")
	}
	script, err := embedded.ReadFile("ui/theme.js")
	if err != nil {
		t.Fatal(err)
	}
	styles := &slowStyles{gates: map[string]chan struct{}{}}
	mux := http.NewServeMux()
	mux.Handle("/css/", styles)
	mux.HandleFunc("/theme.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript")
		_, _ = w.Write(script)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(previewPage)) })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	alloc, cancelAlloc := chromedp.NewExecAllocator(context.Background(),
		append(chromedp.DefaultExecAllocatorOptions[:], chromedp.NoSandbox, chromedp.UserDataDir(t.TempDir()))...)
	ctx, cancelCtx := chromedp.NewContext(alloc)
	ctx, cancelTimeout := context.WithTimeout(ctx, 30*time.Second)
	t.Cleanup(func() { cancelTimeout(); cancelCtx(); cancelAlloc() })
	if _, err := chromedp.Run(ctx, chromedp.Navigate(srv.URL)); err != nil {
		t.Fatal(err)
	}
	return ctx, styles
}

func previewTheme(name string) string {
	return fmt.Sprintf(`{id: %q, name: %q, css: "/css/%s", color: "#000000", scheme: "dark"}`, name, name, name)
}

// settle waits for the given promise, then reports the theme the page shows,
// its stylesheet links and the stored preview.
func settle(t *testing.T, ctx context.Context, promise string) (shown string, links int, stored string) {
	t.Helper()
	out, err := chromedp.Run(ctx, chromedp.Evaluate[struct {
		Shown  string
		Links  int
		Stored string
	}](promise+`.then(() => ({
		shown: getComputedStyle(document.documentElement).getPropertyValue("--t").trim(),
		links: document.querySelectorAll('link[rel="stylesheet"]').length,
		stored: sessionStorage.getItem("syncem.themePreview") || "",
	}))`, chromedp.EvalAwaitPromise))
	if err != nil {
		t.Fatal(err)
	}
	return out.Shown, out.Links, out.Stored
}

func TestThemePreviewCancelWinsOverALoadingStylesheet(t *testing.T) {
	ctx, styles := previewBrowser(t)
	if _, err := chromedp.Run(ctx, chromedp.Evaluate[int](`window.done = Promise.all([SyncemTheme.preview(`+previewTheme("arcade")+`), SyncemTheme.cancel()]); 0`)); err != nil {
		t.Fatal(err)
	}
	styles.release("arcade")
	shown, links, stored := settle(t, ctx, "window.done")
	if shown != "saved" || links != 1 || stored != "" {
		t.Fatalf("after Cancel the page shows %q with %d stylesheets and stored preview %q, want the saved theme alone", shown, links, stored)
	}
}

func TestThemePreviewLatestChoiceWins(t *testing.T) {
	ctx, styles := previewBrowser(t)
	if _, err := chromedp.Run(ctx, chromedp.Evaluate[int](`window.first = SyncemTheme.preview(`+previewTheme("paper")+`); window.second = SyncemTheme.preview(`+previewTheme("arcade")+`); 0`)); err != nil {
		t.Fatal(err)
	}
	styles.release("arcade")
	settle(t, ctx, "window.second")
	styles.release("paper")
	shown, links, stored := settle(t, ctx, "window.first")
	if shown != "arcade" || links != 1 || !strings.Contains(stored, `"arcade"`) {
		t.Fatalf("the page shows %q with %d stylesheets and stored preview %q, want arcade alone", shown, links, stored)
	}
}
