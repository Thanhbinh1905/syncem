// Package testbrowser starts headless Chrome for browser tests and prepares
// Chrome profiles for other tools that drive the UI.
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
	if err := Profile(profile); err != nil {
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

// Profile prepares dir as a Chrome user data directory with the password
// manager off. After a sign-in with a password from a breach list, Chrome opens
// a dialog to change it, and the tab ignores all input while that dialog is open.
func Profile(dir string) error {
	if err := os.MkdirAll(filepath.Join(dir, "Default"), 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "Default", "Preferences"), []byte(preferences), 0o600)
}
