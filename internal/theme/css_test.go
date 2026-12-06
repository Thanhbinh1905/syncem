package theme

import (
	"errors"
	"slices"
	"testing"
)

func checkCSS(src string) ([]string, error) {
	files := map[string]bool{"fonts/a.woff2": true, "icons/dir.svg": true, "img/bg.png": true}
	return CheckCSS("theme.css", []byte(src), func(p string) bool { return files[p] })
}

func TestCheckCSSAcceptsLocalAssets(t *testing.T) {
	refs, err := checkCSS(`
@font-face { font-family: X; src: url(fonts/a.woff2) format("woff2"), local("X"); }
@media (min-width: 600px) { body { background: url("img/bg.png") repeat; } }
@supports (display: grid) { .a { background-image: url( './icons/dir.svg' ); } }
@keyframes spin { to { transform: rotate(360deg); } }
.b::before { content: "url(http://x)"; } /* url(http://comment) */
:root { --x: calc(1px + 2px); }`)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"fonts/a.woff2", "icons/dir.svg", "img/bg.png"}
	if slices.Compare(refs, want) != 0 {
		t.Fatalf("refs = %v, want %v", refs, want)
	}
}

func TestCheckCSSRejects(t *testing.T) {
	cases := map[string]struct{ css, code string }{
		"import":            {`@import "x.css";`, CodeCSSImport},
		"import url":        {`@import url(x.css);`, CodeCSSImport},
		"escaped import":    {`@\69mport "x.css";`, CodeCSSImport},
		"uppercase import":  {`@IMPORT "x.css";`, CodeCSSImport},
		"external url":      {`a { background: url(https://evil.example/x.png) }`, CodeCSSExternalURL},
		"quoted external":   {`a { background: url("//evil.example/x.png") }`, CodeCSSExternalURL},
		"escaped url":       {`a { background: u\72l(https://evil.example/x.png) }`, CodeCSSExternalURL},
		"uppercase url":     {`a { background: URL(http://evil.example/x.png) }`, CodeCSSExternalURL},
		"data url":          {`a { background: url(data:image/png;base64,AAAA) }`, CodeCSSExternalURL},
		"javascript url":    {`a { background: url("javascript:alert(1)") }`, CodeCSSExternalURL},
		"absolute path":     {`a { background: url(/logout) }`, CodeCSSURLPath},
		"parent path":       {`a { background: url(../../logout) }`, CodeCSSURLPath},
		"escaped parent":    {`a { background: url(\2e\2e/x.png) }`, CodeCSSURLPath},
		"backslash path":    {`a { background: url("img\\..\\..\\x.png") }`, CodeCSSURLPath},
		"query":             {`a { background: url(img/bg.png?x=1) }`, CodeCSSURLPath},
		"missing file":      {`a { background: url(img/none.png) }`, CodeCSSURLMissing},
		"image-set":         {`a { background: image-set("img/bg.png" 1x) }`, CodeCSSFunction},
		"src function":      {`a { background: src("img/bg.png") }`, CodeCSSFunction},
		"expression":        {`a { width: expression(alert(1)) }`, CodeCSSFunction},
		"unknown at-rule":   {`@namespace svg url(http://www.w3.org/2000/svg);`, CodeCSSAtRule},
		"binding":           {`a { -moz-binding: url(img/bg.png) }`, CodeCSSProperty},
		"behavior":          {`a { behavior: url(img/bg.png) }`, CodeCSSProperty},
		"unterminated":      {`a { content: "x }`, CodeCSSSyntax},
		"unclosed comment":  {`a { color: red } /* x`, CodeCSSSyntax},
		"bad url token":     {`a { background: url(img/bg.png x) }`, CodeCSSSyntax},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := checkCSS(c.css)
			var e *Error
			if !errors.As(err, &e) || e.Code != c.code {
				t.Fatalf("err = %v, want code %s", err, c.code)
			}
		})
	}
}
