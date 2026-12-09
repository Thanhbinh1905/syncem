// Package testbrowser starts headless Chrome for browser tests.
package testbrowser

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// preferences turn off the password manager. The tests sign in with a password
// that is in breach lists, so Chrome would open a dialog to change it, and the
// tab ignores all input while that dialog is open.
const preferences = `{"credentials_enable_service": false, "profile": {"password_manager_enabled": false, "password_manager_leak_detection": false}}`

const stepBudget = 30 * time.Second

// New starts a browser for t and returns a context for its steps, which
// expires after stepBudget. Outside CI it skips t when google-chrome is missing.
//
// chromedp starts the browser in the first action and ends it with that
// action's context, so New starts it with the test's context: a cold start
// while other packages run their tests can take most of stepBudget.
func New(t *testing.T) context.Context {
	t.Helper()
	if _, err := exec.LookPath("google-chrome"); err != nil && os.Getenv("CI") == "" {
		t.Skip("no google-chrome")
	}
	profile := t.TempDir()
	if err := os.MkdirAll(filepath.Join(profile, "Default"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profile, "Default", "Preferences"), []byte(preferences), 0o600); err != nil {
		t.Fatal(err)
	}
	alloc, cancelAlloc := chromedp.NewExecAllocator(t.Context(),
		append(chromedp.DefaultExecAllocatorOptions[:], chromedp.NoSandbox, chromedp.UserDataDir(profile))...)
	t.Cleanup(cancelAlloc)
	browser, cancelBrowser := chromedp.NewContext(alloc)
	t.Cleanup(cancelBrowser)
	if err := chromedp.Do(browser, chromedp.Navigate("about:blank")); err != nil {
		t.Fatalf("start the browser: %v", err)
	}
	ctx, cancel := context.WithTimeout(browser, stepBudget)
	t.Cleanup(cancel)
	return ctx
}
