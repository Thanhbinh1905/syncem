package app_test

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/Thanhbinh1905/syncem/internal/apptest"
	"github.com/Thanhbinh1905/syncem/internal/control"
	"github.com/Thanhbinh1905/syncem/internal/policy"
	"github.com/Thanhbinh1905/syncem/internal/testbrowser"
)

func TestHandoffAsksBeforeSwitchingAccounts(t *testing.T) {
	n := apptest.Start(t, apptest.Options{})
	ctrl := n.App.Control
	invite, _, err := ctrl.CreateInvite(control.InviteSpec{Name: "lan"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ctrl.AcceptInvite(invite, "password9"); err != nil {
		t.Fatal(err)
	}
	handoff := func(user, password string) string {
		u, err := ctrl.Login(user, password)
		if err != nil {
			t.Fatal(err)
		}
		tok, _, err := ctrl.NewSession(u.ID, policy.KindBrowser, "test", time.Hour, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		return n.URL + "/__syncem/handoff#" + url.Values{"t": {tok}, "n": {"/"}}.Encode()
	}

	ctx := testbrowser.New(t)
	signedInAs := func(want string) {
		t.Helper()
		if err := chromedp.Do(ctx, chromedp.WaitVisible(chromedp.CSS("#logout"))); err != nil {
			t.Fatal(err)
		}
		got, err := chromedp.Run(ctx, chromedp.Evaluate[string](`(() => {
			const r = new XMLHttpRequest();
			r.open("GET", "/api/me", false);
			r.send();
			return JSON.parse(r.responseText).name;
		})()`))
		if err != nil || got != want {
			t.Fatalf("signed in as %q, want %q: %v", got, want, err)
		}
	}
	ask := func() {
		t.Helper()
		if err := chromedp.Do(ctx, chromedp.Navigate(handoff("lan", "password9")), chromedp.WaitVisible(chromedp.CSS("main form"))); err != nil {
			t.Fatal(err)
		}
		msg, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.querySelector("#msg").textContent`))
		if err != nil || !strings.Contains(msg, apptest.Admin) || !strings.Contains(msg, "lan") {
			t.Fatalf("question %q does not name both accounts: %v", msg, err)
		}
	}

	for range 2 {
		if err := chromedp.Do(ctx, chromedp.Navigate(handoff(apptest.Admin, apptest.Password))); err != nil {
			t.Fatal(err)
		}
		signedInAs(apptest.Admin)
	}

	ask()
	if err := chromedp.Do(ctx, chromedp.Click(chromedp.CSS("main .go"))); err != nil {
		t.Fatal(err)
	}
	signedInAs(apptest.Admin)

	ask()
	if err := chromedp.Do(ctx, chromedp.WaitVisible(chromedp.CSS("main .link-btn:enabled")), chromedp.Click(chromedp.CSS("main .link-btn"))); err != nil {
		t.Fatal(err)
	}
	signedInAs("lan")
}
