package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"

	"github.com/Thanhbinh1905/syncem/internal/testbrowser"
)

// tapMarks draws a fading circle wherever the pointer goes down, so the GIF
// shows where each tap lands.
const tapMarks = `addEventListener("pointerdown", (e) => {
  const d = document.createElement("div");
  Object.assign(d.style, {position: "fixed", left: (e.clientX - 22) + "px", top: (e.clientY - 22) + "px",
    width: "44px", height: "44px", borderRadius: "50%", background: "rgba(40, 40, 40, .22)",
    border: "2px solid rgba(40, 40, 40, .35)", pointerEvents: "none", zIndex: 2147483647});
  document.documentElement.appendChild(d);
  d.animate([{transform: "scale(.6)", opacity: 1}, {transform: "scale(1.15)", opacity: 0}], {duration: 650, easing: "ease-out"}).onfinish = () => d.remove();
}, true);`

func newBrowser(proxyAddr, profile string) (context.Context, context.CancelFunc, error) {
	if err := testbrowser.Profile(profile); err != nil {
		return nil, nil, err
	}
	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.NoSandbox,
		chromedp.UserDataDir(profile),
		chromedp.ProxyServer("http://"+proxyAddr),
		chromedp.Flag("proxy-bypass-list", "<-loopback>"),
		chromedp.Flag("ignore-certificate-errors", true),
		chromedp.Flag("hide-scrollbars", true),
		chromedp.Flag("font-render-hinting", "none"),
		chromedp.Flag("lang", "en-US"),
	)
	alloc, cancelAlloc := chromedp.NewExecAllocator(context.Background(), opts...)
	ctx, cancelCtx := chromedp.NewContext(alloc)
	ctx, cancelTimeout := context.WithTimeout(ctx, 3*time.Minute)
	return ctx, func() { cancelTimeout(); cancelCtx(); cancelAlloc() }, nil
}

func signIn(ctx context.Context, base string) error {
	if _, err := chromedp.Call(ctx, network.Enable, network.EnableParams{}); err != nil {
		return err
	}
	if _, err := chromedp.Call(ctx, network.SetExtraHTTPHeaders, network.SetExtraHTTPHeadersParams{Headers: network.Headers{"Accept-Language": "en-US,en;q=0.9"}}); err != nil {
		return err
	}
	if _, err := chromedp.Call(ctx, page.AddScriptToEvaluateOnNewDocument, page.AddScriptToEvaluateOnNewDocumentParams{Source: tapMarks}); err != nil {
		return err
	}
	return chromedp.Do(ctx,
		chromedp.Navigate(base+"/login"),
		chromedp.SetValue(`input[name=user]`, admin),
		chromedp.SetValue(`input[name=password]`, password),
		chromedp.Click(`form button[type=submit]`),
		chromedp.WaitVisible(`.files .row`),
	)
}

func screenshots(ctx context.Context, out string, pc, laptop *node) error {
	if err := chromedp.Do(ctx, chromedp.EmulateViewport(1280, 800, chromedp.EmulateScale(2))); err != nil {
		return err
	}
	shots := []struct {
		file, url, ready string
	}{
		{"files.png", "https://" + laptop.domain + "/Photos/Iceland%202026/", `.files .row .thumb img`},
		{"users.png", "https://" + pc.domain + "/__syncem/manage#users", `[data-page=manage] .item`},
		{"machines.png", "https://" + pc.domain + "/__syncem/manage#machines", `.mbox`},
		{"access.png", "https://" + pc.domain + "/__syncem/manage#access", `#access-name`},
	}
	for _, s := range shots {
		if err := chromedp.Do(ctx,
			navigateKeepingLogin(s.url),
			chromedp.WaitVisible(s.ready),
			chromedp.Sleep(1500*time.Millisecond),
		); err != nil {
			return fmt.Errorf("%s: %w", s.file, err)
		}
		buf, err := chromedp.Run(ctx, chromedp.CaptureScreenshot())
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(out, s.file), buf, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// navigateKeepingLogin opens url. A node other than the one signed in to
// receives the login through the same handoff the UI uses.
func navigateKeepingLogin(to string) chromedp.Action[chromedp.Void] {
	return chromedp.Func(func(ctx context.Context, _ *chromedp.Target) error {
		here, err := chromedp.Run(ctx, chromedp.Location())
		if err != nil {
			return err
		}
		if origin(here) == origin(to) {
			return chromedp.Do(ctx, chromedp.Navigate(to))
		}
		return chromedp.Do(ctx,
			js(fmt.Sprintf(`SyncemPaths.handoff(%q, "/")`, origin(to))),
			chromedp.Sleep(500*time.Millisecond),
			chromedp.WaitReady(`body`),
			chromedp.Navigate(to),
		)
	})
}

func origin(u string) string {
	p, err := url.Parse(u)
	if err != nil {
		return ""
	}
	return p.Scheme + "://" + p.Host
}

type recorder struct {
	frames []frame
	last   time.Time
}

// record captures frames for d, each lasting until the next one is taken.
func (r *recorder) record(ctx context.Context, d time.Duration) error {
	for end := time.Now().Add(d); time.Now().Before(end); {
		cctx, cancel := context.WithTimeout(ctx, time.Second)
		buf, err := chromedp.Run(cctx, chromedp.CaptureScreenshot())
		cancel()
		if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
			continue // the page is between documents
		}
		if err != nil {
			return err
		}
		img, err := png.Decode(bytes.NewReader(buf))
		if err != nil {
			return err
		}
		rgba := image.NewRGBA(img.Bounds())
		draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
		now := time.Now()
		if n := len(r.frames); n > 0 {
			r.frames[n-1].delay = now.Sub(r.last)
		}
		r.frames = append(r.frames, frame{img: rgba, delay: 100 * time.Millisecond})
		r.last = now
	}
	return nil
}

func (r *recorder) hold(d time.Duration) { r.frames[len(r.frames)-1].delay += d }

// demo records the phone story: upload on pc, open laptop, share a photo.
func demo(ctx context.Context, out, scratch string, pc *node) error {
	ticket := filepath.Join(scratch, "Concert tickets.pdf")
	if err := writeSized(ticket, 342_118, time.Now()); err != nil {
		return err
	}
	var r recorder
	// until evaluates expr until it is true. Each try has its own deadline,
	// since an evaluation started just before a navigation never returns.
	until := func(expr string) chromedp.Action[chromedp.Void] {
		return chromedp.Func(func(ctx context.Context, t *chromedp.Target) error {
			for {
				tctx, cancel := context.WithTimeout(ctx, time.Second)
				ok, _ := chromedp.Evaluate[bool](expr)(tctx, t)
				cancel()
				if ok {
					return nil
				}
				select {
				case <-ctx.Done():
					return fmt.Errorf("waiting for %s: %w", expr, ctx.Err())
				case <-time.After(50 * time.Millisecond):
				}
			}
		})
	}
	shown := func(sel string) string {
		return fmt.Sprintf(`!!document.querySelector(%q)?.getClientRects().length`, sel)
	}
	wait := func(sel string) chromedp.Action[chromedp.Void] { return until(shown(sel)) }
	at := func(path string) chromedp.Action[chromedp.Void] {
		return until(fmt.Sprintf(`location.pathname === %q && %s`, path, shown(".files .row")))
	}
	tap := func(find string) chromedp.Action[chromedp.Void] {
		return chromedp.Steps(until(`!!(`+find+`)`), js(`(() => {
			const el = `+find+`, b = el.getBoundingClientRect();
			dispatchEvent(new PointerEvent("pointerdown", {clientX: b.x + b.width / 2, clientY: b.y + b.height / 2}));
			setTimeout(() => el.click(), 150);
		})()`))
	}
	css := func(sel string) string { return fmt.Sprintf("document.querySelector(%q)", sel) }
	rec := func(d time.Duration) chromedp.Action[chromedp.Void] {
		return chromedp.Func(func(ctx context.Context, _ *chromedp.Target) error { return r.record(ctx, d) })
	}
	hold := func(d time.Duration) chromedp.Action[chromedp.Void] {
		return chromedp.Func(func(context.Context, *chromedp.Target) error { r.hold(d); return nil })
	}
	steps := []struct {
		name string
		acts []chromedp.Action[chromedp.Void]
	}{
		{"open pc", []chromedp.Action[chromedp.Void]{
			chromedp.EmulateViewport(390, 844, chromedp.EmulateScale(2), chromedp.EmulateMobile, chromedp.EmulateTouch),
			chromedp.Navigate("https://" + pc.domain + "/"),
			wait(`.files .row`), wait(`#route`), chromedp.Sleep(time.Second),
			rec(300 * time.Millisecond), hold(900 * time.Millisecond),
		}},
		{"upload", []chromedp.Action[chromedp.Void]{
			js(`(() => { const b = document.querySelector("#upload").getBoundingClientRect();
				dispatchEvent(new PointerEvent("pointerdown", {clientX: b.x + b.width / 2, clientY: b.y + b.height / 2})); })()`),
			rec(400 * time.Millisecond),
			chromedp.SetUploadFiles(`#upload input[type=file]`, []string{ticket}, chromedp.NodeReady),
			rec(1500 * time.Millisecond), hold(500 * time.Millisecond),
		}},
		{"choose laptop", []chromedp.Action[chromedp.Void]{
			tap(css(`#node`)), rec(1500 * time.Millisecond),
			tap(css(`.sheet .tile:not([aria-current])`)), rec(time.Second),
			until(`location.host === "laptop.example.com" && ` + shown(".files .row")), wait(`#route`), rec(900 * time.Millisecond),
		}},
		{"open the album", []chromedp.Action[chromedp.Void]{
			tap(rowByName("Photos", "row-main")), rec(300 * time.Millisecond), at("/Photos/"), rec(600 * time.Millisecond),
			tap(rowByName("Iceland 2026", "row-main")), rec(300 * time.Millisecond), at("/Photos/Iceland%202026/"),
			wait(`.files .row .thumb img`), rec(900 * time.Millisecond), hold(600 * time.Millisecond),
		}},
		{"create a public link", []chromedp.Action[chromedp.Void]{
			tap(rowByName("Glacier lagoon.jpg", "more")), rec(time.Second),
			tap(css(`.sheet [data-act=link]`)), rec(1200 * time.Millisecond),
			tap(css(`.sheet .link-form [type=submit]`)), rec(1500 * time.Millisecond),
			hold(2500 * time.Millisecond),
		}},
	}
	for _, s := range steps {
		sctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		err := chromedp.Do(sctx, s.acts...)
		cancel()
		if err != nil {
			return fmt.Errorf("demo step %q: %w", s.name, err)
		}
	}
	f, err := os.Create(filepath.Join(out, "demo.gif"))
	if err != nil {
		return err
	}
	if err := encodeGIF(f, r.frames); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func rowByName(name, part string) string {
	return fmt.Sprintf(`[...document.querySelectorAll(".files .row")].find((r) => r.querySelector(".name").textContent.trim() === %q)?.querySelector(%q)`, name, "."+part)
}

func js(expr string) chromedp.Action[chromedp.Void] {
	return chromedp.Func(func(ctx context.Context, t *chromedp.Target) error {
		_, err := chromedp.Evaluate[int](expr+"; 0")(ctx, t)
		return err
	})
}
