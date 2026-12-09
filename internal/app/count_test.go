package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"

	"github.com/Thanhbinh1905/syncem/internal/apptest"
	"github.com/Thanhbinh1905/syncem/internal/testbrowser"
)

func TestFilesCountsOneItemInTheSingular(t *testing.T) {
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
	ctx := testbrowser.New(t)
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
