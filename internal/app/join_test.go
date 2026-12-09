package app_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"

	"github.com/Thanhbinh1905/syncem/internal/apptest"
	"github.com/Thanhbinh1905/syncem/internal/testbrowser"
)

func TestDevicesJoinLinkInBrowser(t *testing.T) {
	n := apptest.Start(t, apptest.Options{})
	ctx := testbrowser.New(t)

	if err := chromedp.Do(ctx, chromedp.Navigate(n.URL+"/login?next="+url.QueryEscape("/__syncem/manage#machines")),
		chromedp.SetValue(chromedp.CSS(`input[name=user]`), apptest.Admin),
		chromedp.SetValue(chromedp.CSS(`input[name=password]`), apptest.Password),
		chromedp.Click(chromedp.CSS(`form button[type=submit]`)),
		chromedp.WaitVisible(chromedp.CSS(`#add-node`))); err != nil {
		t.Fatalf("open Devices: %v", err)
	}
	if err := chromedp.Do(ctx, chromedp.Click(chromedp.CSS(`#add-node`)),
		chromedp.SetValue(chromedp.CSS(`.sheet input[name=other]`), n.URL),
		chromedp.Click(chromedp.CSS(`.sheet button[type=submit]`)),
		chromedp.WaitVisible(chromedp.CSS(`.sheet button[data-copy*="/__syncem/join#"]`))); err != nil {
		t.Fatalf("create join code: %v", err)
	}
	link, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.querySelector('.sheet button[data-copy*="/__syncem/join#"]').dataset.copy`))
	if err != nil {
		t.Fatal(err)
	}
	_, code, _ := strings.Cut(link, "#")
	if !strings.HasPrefix(code, "sj1.") {
		t.Fatal("Devices did not show a join link")
	}
	install, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.querySelector('.sheet button[data-copy*="--join-stdin"]').dataset.copy`))
	if err != nil {
		t.Fatal(err)
	}
	// Leave the manage page first: once the session ends, its access poll gets
	// a 401 and sends the page to /login, which aborts the navigation to /logout.
	if err := chromedp.Do(ctx, chromedp.Navigate("about:blank"), chromedp.Navigate(n.URL+"/logout")); err != nil {
		t.Fatal(err)
	}
	for _, theme := range []struct{ id, lang string }{{"notebook", "en"}, {"pixel-paper", "vi"}, {"arcade", "en"}} {
		if err := chromedp.Do(ctx, chromedp.Navigate(n.URL+"/login")); err != nil {
			t.Fatal(err)
		}
		cookies := fmt.Sprintf(`document.cookie = %q; document.cookie = %q; true`,
			"syncem_theme="+theme.id+"; Path=/", "syncem_lang="+theme.lang+"; Path=/")
		if _, err := chromedp.Run(ctx, chromedp.Evaluate[bool](cookies)); err != nil {
			t.Fatal(err)
		}
		if err := chromedp.Do(ctx, chromedp.Navigate(link),
			chromedp.WaitVisible(chromedp.CSS(`html[data-theme="`+theme.id+`"][lang="`+theme.lang+`"] #join-copy`))); err != nil {
			t.Fatalf("%s: %v", theme.id, err)
		}
		got, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.querySelector('#join-command').value`))
		if err != nil || got != install {
			t.Fatalf("%s: join page did not show the Devices install command: %v", theme.id, err)
		}
	}
	if err := chromedp.Do(ctx, chromedp.Navigate(n.URL+"/__syncem/join#sj1.%27%3Becho"),
		chromedp.WaitVisible(chromedp.CSS(`#join-missing`))); err != nil {
		t.Fatal(err)
	}
}
