package links

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

func isHTML(name string) bool {
	ext := strings.ToLower(path.Ext(name))
	return ext == ".html" || ext == ".htm"
}

// viewed looks for the cookie of an earlier view; see Store.Viewed.
func (h *Handler) viewed(r *http.Request, l Link) (again, owed bool) {
	for _, c := range r.Cookies() {
		if c.Name == resumeCookie {
			a, o := h.store.Viewed(c.Value, l.ID)
			again, owed = again || a, owed || o
		}
	}
	return again, owed
}

// view sends a shared HTML file to the frame in the link's page, counting it
// unless this browser viewed it already (again). The sandbox gives the file an
// opaque origin, so its scripts reach neither this origin's cookies and storage
// nor the page around the frame. A sandbox cannot stop a top-level page from
// navigating itself, so any other way of opening the URL goes to the link's
// page. Browsers too old to send Sec-Fetch-Dest get the file without scripts.
func (h *Handler) view(w http.ResponseWriter, r *http.Request, l Link, real, full string, again bool) {
	sandbox := "sandbox"
	switch r.Header.Get("Sec-Fetch-Dest") {
	case "iframe":
		sandbox = "sandbox allow-scripts"
	case "":
	default:
		http.Redirect(w, r, r.URL.EscapedPath(), http.StatusSeeOther)
		return
	}
	f, info, err := h.svc.Open(r.Context(), real)
	if err != nil {
		h.gone(w, r)
		return
	}
	defer f.Close()
	page, err := framed(f, h.pages.AssetURL("share-frame.js"))
	if err != nil {
		h.log.Warn("public link view", "link", l.ID, "err", err)
		h.gone(w, r)
		return
	}
	if r.Method == http.MethodGet && !again {
		w = &download{ResponseWriter: w, h: h, r: r, l: l, path: full, version: version(full, info), size: info.Size(), view: true, base: w.Header().Clone()}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", sandbox+"; frame-ancestors 'self'")
	w.Header().Set("X-Frame-Options", "SAMEORIGIN")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		_, _ = io.Copy(w, page)
	}
}

const headSize = 64 << 10 // how much of a page is searched for its charset and doctype

// framed is the page as UTF-8 with a script added right after its doctype, as
// anything before the doctype would switch the browser to quirks mode.
func framed(page io.Reader, script string) (io.Reader, error) {
	raw := bufio.NewReaderSize(page, headSize)
	head, err := raw.Peek(headSize)
	if err != nil && err != io.EOF {
		return nil, err
	}
	decoded, err := charset.NewReaderLabel(charsetOf(head), raw)
	if err != nil {
		return nil, err
	}
	text := bufio.NewReaderSize(decoded, headSize)
	if bom, _ := text.Peek(3); string(bom) == "\ufeff" {
		_, _ = text.Discard(3)
	}
	if head, err = text.Peek(headSize); err != nil && err != io.EOF {
		return nil, err
	}
	doctype := bytes.Clone(head[:doctypeEnd(head)])
	_, _ = text.Discard(len(doctype))
	return io.MultiReader(bytes.NewReader(doctype), strings.NewReader(fmt.Sprintf("<script src=%q></script>", script)), text), nil
}

// charsetOf names the encoding a page declares in a byte order mark or a meta
// tag, or utf-8.
func charsetOf(head []byte) string {
	switch {
	case bytes.HasPrefix(head, []byte("\xff\xfe")):
		return "utf-16le"
	case bytes.HasPrefix(head, []byte("\xfe\xff")):
		return "utf-16be"
	case bytes.HasPrefix(head, []byte("\ufeff")):
		return "utf-8"
	}
	z := html.NewTokenizer(bytes.NewReader(head))
	for {
		switch z.Next() {
		case html.ErrorToken:
			return "utf-8"
		case html.StartTagToken, html.SelfClosingTagToken:
			t := z.Token()
			if t.Data == "body" {
				return "utf-8"
			}
			if t.Data != "meta" {
				continue
			}
			attr := map[string]string{}
			for _, a := range t.Attr {
				attr[a.Key] = a.Val
			}
			label := attr["charset"]
			if label == "" && strings.EqualFold(attr["http-equiv"], "content-type") {
				_, params, _ := mime.ParseMediaType(attr["content"])
				label = params["charset"]
			}
			// A meta tag that could be read as ASCII cannot be in UTF-16.
			if e, name := charset.Lookup(label); e != nil && !strings.HasPrefix(name, "utf-16") {
				return name
			}
		}
	}
}

// doctypeEnd is the offset just after the page's doctype, or 0 without one.
func doctypeEnd(head []byte) int {
	z := html.NewTokenizer(bytes.NewReader(head))
	for end := 0; ; {
		t := z.Next()
		end += len(z.Raw())
		switch {
		case t == html.DoctypeToken:
			return end
		case t == html.CommentToken, t == html.TextToken && len(bytes.TrimSpace(z.Raw())) == 0:
		default:
			return 0
		}
	}
}
