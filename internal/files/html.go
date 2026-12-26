package files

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

// IsHTML reports whether the UI shows a file as a page.
func IsHTML(name string) bool {
	ext := strings.ToLower(path.Ext(name))
	return ext == ".html" || ext == ".htm"
}

// ServeHTML sends an HTML file to the frame of a viewer page, with script added
// to it. The sandbox gives the file an opaque origin, so its scripts reach
// neither this origin's cookies and storage nor the page around the frame. The
// server's sameSite middleware keeps the session out of the file's requests to
// this node, which it recognizes by their Sec-Fetch headers. Browsers send none
// over plain HTTP, and old ones never do, so there the file gets no scripts and
// no network at all.
//
// A sandbox cannot stop a top-level page from navigating itself, so any other
// way of opening the URL goes to the same path without the query. ServeHTML
// writes nothing when it returns an error.
func ServeHTML(w http.ResponseWriter, r *http.Request, page io.Reader, script string) error {
	csp, send := "sandbox allow-scripts", io.Copy
	switch r.Header.Get("Sec-Fetch-Dest") {
	case "iframe":
		script = fmt.Sprintf("<script src=%q></script>", script)
	case "":
		csp = "sandbox allow-popups allow-popups-to-escape-sandbox; default-src data: blob: 'unsafe-inline'"
		script, send = "", copyWithTabLinks
	default:
		http.Redirect(w, r, r.URL.EscapedPath(), http.StatusSeeOther)
		return nil
	}
	page, err := framed(page, script)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", csp+"; frame-ancestors 'self'")
	w.Header().Set("X-Frame-Options", "SAMEORIGIN")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		_, _ = send(w, page)
	}
	return nil
}

// copyWithTabLinks copies a page and makes its links open a new tab, except
// links within the page. Without scripts, a link would load in the frame, which
// refuses other sites.
func copyWithTabLinks(w io.Writer, page io.Reader) (n int64, err error) {
	z := html.NewTokenizer(page)
	for {
		kind := z.Next()
		out := z.Raw()
		if kind == html.StartTagToken || kind == html.SelfClosingTagToken {
			out = bytes.Clone(out)
			if t := z.Token(); t.Data == "a" || t.Data == "area" {
				out = tabLink(t, out)
			}
		}
		m, err := w.Write(out)
		n += int64(m)
		if err != nil {
			return n, err
		}
		if kind == html.ErrorToken {
			return n, z.Err()
		}
	}
}

func tabLink(t html.Token, raw []byte) []byte {
	attrs := []html.Attribute{{Key: "target", Val: "_blank"}, {Key: "rel", Val: "noopener noreferrer"}}
	outside := false
	for _, a := range t.Attr {
		switch a.Key {
		case "href", "xlink:href":
			outside = !strings.HasPrefix(strings.TrimSpace(a.Val), "#")
		case "target", "rel":
			continue
		}
		attrs = append(attrs, a)
	}
	if !outside {
		return raw
	}
	t.Attr = attrs
	return []byte(t.String())
}

const (
	headSize    = 64 << 10 // how much of a page is searched for its charset
	doctypeSize = 1 << 20  // how much of a page is searched for the end of its doctype
)

// framed is the page as UTF-8 with insert added right after its doctype, as
// anything before the doctype would switch the browser to quirks mode.
func framed(page io.Reader, insert string) (io.Reader, error) {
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
	var start bytes.Buffer
	end, err := doctypeEnd(io.TeeReader(text, &start))
	if err != nil {
		return nil, err
	}
	doctype := bytes.NewReader(start.Next(end))
	return io.MultiReader(doctype, strings.NewReader(insert), &start, text), nil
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

// doctypeEnd is the offset just after the page's doctype, or 0 without one in
// the first doctypeSize bytes.
func doctypeEnd(page io.Reader) (int, error) {
	z := html.NewTokenizer(page)
	z.SetMaxBuf(doctypeSize)
	for end := 0; end < doctypeSize; {
		t := z.Next()
		end += len(z.Raw())
		switch {
		case t == html.DoctypeToken:
			return end, nil
		case t == html.CommentToken, t == html.TextToken && len(bytes.TrimSpace(z.Raw())) == 0:
		case t == html.ErrorToken && z.Err() != io.EOF && z.Err() != html.ErrBufferExceeded:
			return 0, z.Err()
		default:
			return 0, nil
		}
	}
	return 0, nil
}
