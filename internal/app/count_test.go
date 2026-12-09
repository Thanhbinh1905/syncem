package app_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/Thanhbinh1905/syncem/internal/apptest"
)

func TestFilesCountsOneItemInTheSingular(t *testing.T) {
	if _, err := exec.LookPath("google-chrome"); err != nil && os.Getenv("CI") == "" {
		t.Skip("no google-chrome")
	}
	n := apptest.Start(t, apptest.Options{})
	for _, f := range []string{"Album/one.jpg", "Docs/a.txt", "Docs/b.txt"} {
		path := filepath.Join(n.Root, f)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	alloc, cancelAlloc := chromedp.NewExecAllocator(context.Background(),
		append(chromedp.DefaultExecAllocatorOptions[:], chromedp.NoSandbox, chromedp.UserDataDir(t.TempDir()))...)
	defer cancelAlloc()
	ctx, cancel := chromedp.NewContext(alloc)
	defer cancel()
	ctx, timeout := context.WithTimeout(ctx, 30*time.Second)
	defer timeout()
	if err := chromedp.Do(ctx, chromedp.Navigate(n.URL+"/login")); err != nil {
		t.Fatal(err)
	}
	if _, err := chromedp.Run(ctx, chromedp.Evaluate[int](`document.cookie = "syncem_lang=en; Path=/"; 0`)); err != nil {
		t.Fatal(err)
	}
	if err := chromedp.Do(ctx, chromedp.Navigate(n.URL+"/login"),
		chromedp.SetValue(chromedp.CSS(`input[name=user]`), apptest.Admin),
		chromedp.SetValue(chromedp.CSS(`input[name=password]`), apptest.Password),
		chromedp.Click(chromedp.CSS(`form button[type=submit]`)),
		chromedp.WaitVisible(chromedp.CSS(`.files .row`))); err != nil {
		t.Fatal(err)
	}
	text := func(sel string) string {
		got, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.querySelector(`+"`"+sel+"`"+`).textContent.replace(/\s+/g, " ").trim()`))
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	meta := func(name string) string {
		return text(`.files .row:has(.row-main[href$="/` + name + `/"]) .meta`)
	}
	if got := meta("Album"); !strings.HasPrefix(got, "1 item ") {
		t.Errorf("Album row says %q, want 1 item", got)
	}
	if got := meta("Docs"); !strings.HasPrefix(got, "2 items ") {
		t.Errorf("Docs row says %q, want 2 items", got)
	}
	if err := chromedp.Do(ctx, chromedp.Navigate(n.URL+"/Album/"), chromedp.WaitVisible(chromedp.CSS(`.files .row`))); err != nil {
		t.Fatal(err)
	}
	if got := text(`.summary`); got != "1 item · 1 B" {
		t.Errorf("Album summary says %q, want %q", got, "1 item · 1 B")
	}
}
