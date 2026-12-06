package theme

import (
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Theme stylesheets may only reach files of their own theme: the checks below
// run on CSS tokens (CSS Syntax Level 3), after escapes are decoded, so
// u\72l( or @\69mport cannot slip through.

var allowedAtRules = []string{"media", "supports", "font-face", "keyframes", "-webkit-keyframes", "layer", "container", "property"}

var deniedFunctions = []string{"image-set", "-webkit-image-set", "src", "expression", "element", "-moz-element", "paint", "attr"}

var deniedProperties = []string{"-moz-binding", "behavior"}

// CheckCSS validates a theme stylesheet named file. exists reports whether a
// theme file exists. It returns the files the stylesheet refers to, sorted.
func CheckCSS(file string, src []byte, exists func(string) bool) ([]string, error) {
	if !utf8.Valid(src) {
		return nil, fail(CodeCSSSyntax, file, "not UTF-8")
	}
	toks, err := tokenize(string(src))
	if err != nil {
		return nil, fail(CodeCSSSyntax, file, "%s", err.Error())
	}
	var refs []string
	addRef := func(raw string) error {
		ref, e := cssRef(file, raw, exists)
		if e != nil {
			return e
		}
		if !slices.Contains(refs, ref) {
			refs = append(refs, ref)
		}
		return nil
	}
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		name := strings.ToLower(t.value)
		switch t.kind {
		case tAtKeyword:
			if name == "import" {
				return nil, fail(CodeCSSImport, file, "@import is not allowed: put every rule in theme.css")
			}
			if !slices.Contains(allowedAtRules, name) {
				return nil, fail(CodeCSSAtRule, file, "@%s is not allowed", name)
			}
		case tURL:
			if err := addRef(t.value); err != nil {
				return nil, err
			}
		case tFunction:
			if slices.Contains(deniedFunctions, name) {
				return nil, fail(CodeCSSFunction, file, "%s() is not allowed", name)
			}
			if name == "url" {
				j := i + 1
				for j < len(toks) && toks[j].kind == tSpace {
					j++
				}
				if j >= len(toks) || toks[j].kind != tString {
					return nil, fail(CodeCSSSyntax, file, "url() needs one path")
				}
				if err := addRef(toks[j].value); err != nil {
					return nil, err
				}
			}
		case tIdent:
			if slices.Contains(deniedProperties, name) {
				return nil, fail(CodeCSSProperty, file, "%s is not allowed", name)
			}
		}
	}
	slices.Sort(refs)
	return refs, nil
}

// cssRef resolves a url() value against the stylesheet. Only a plain relative
// path to a theme file passes: no scheme, no data:, no query, no "..".
func cssRef(file, raw string, exists func(string) bool) (string, *Error) {
	v := strings.TrimSpace(raw)
	switch {
	case strings.Contains(v, ":") || strings.HasPrefix(v, "//"):
		return "", fail(CodeCSSExternalURL, file, "url(%s) is not a file of this theme", v)
	case v == "" || strings.HasPrefix(v, "/") || strings.ContainsAny(v, "\\?#%") || hasControl(v):
		return "", fail(CodeCSSURLPath, file, "url(%s) must be a relative path such as fonts/x.woff2", v)
	}
	ref := path.Join(path.Dir(file), v)
	if ref == ".." || strings.HasPrefix(ref, "../") || slices.Contains(strings.Split(v, "/"), "..") {
		return "", fail(CodeCSSURLPath, file, "url(%s) leaves the theme folder", v)
	}
	if !exists(ref) {
		return "", fail(CodeCSSURLMissing, file, "url(%s): no such file in the theme", v)
	}
	return ref, nil
}

func hasControl(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

type tokKind int

const (
	tOther tokKind = iota
	tSpace
	tIdent
	tFunction
	tAtKeyword
	tString
	tURL
)

type token struct {
	kind  tokKind
	value string
}

type syntaxError string

func (e syntaxError) Error() string { return string(e) }

type lexer struct {
	s   []rune
	pos int
}

func tokenize(src string) ([]token, error) {
	lx := &lexer{s: []rune(src)}
	var out []token
	for lx.pos < len(lx.s) {
		t, err := lx.next()
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

func (lx *lexer) peek(n int) rune {
	if lx.pos+n < len(lx.s) {
		return lx.s[lx.pos+n]
	}
	return -1
}

func isSpace(r rune) bool { return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' }
func isNameStart(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '_' || r >= 0x80
}
func isName(r rune) bool { return isNameStart(r) || r >= '0' && r <= '9' || r == '-' }
func isHex(r rune) bool {
	return r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F'
}

// validEscape reports whether a backslash at offset n starts an escape.
func (lx *lexer) validEscape(n int) bool {
	return lx.peek(n) == '\\' && lx.peek(n+1) != '\n' && lx.peek(n+1) != -1
}

func (lx *lexer) startsIdent(n int) bool {
	switch r := lx.peek(n); {
	case r == '-':
		return isNameStart(lx.peek(n+1)) || lx.peek(n+1) == '-' || lx.validEscape(n+1)
	case isNameStart(r):
		return true
	default:
		return lx.validEscape(n)
	}
}

// escape consumes an escape after its backslash.
func (lx *lexer) escape() rune {
	if !isHex(lx.peek(0)) {
		r := lx.s[lx.pos]
		lx.pos++
		return r
	}
	start := lx.pos
	for lx.pos < len(lx.s) && lx.pos-start < 6 && isHex(lx.s[lx.pos]) {
		lx.pos++
	}
	n, _ := strconv.ParseUint(string(lx.s[start:lx.pos]), 16, 32)
	if isSpace(lx.peek(0)) {
		lx.pos++
	}
	if n == 0 || n > utf8.MaxRune || n >= 0xd800 && n <= 0xdfff {
		return utf8.RuneError
	}
	return rune(n)
}

func (lx *lexer) name() string {
	var b strings.Builder
	for lx.pos < len(lx.s) {
		switch {
		case isName(lx.s[lx.pos]):
			b.WriteRune(lx.s[lx.pos])
			lx.pos++
		case lx.validEscape(0):
			lx.pos++
			b.WriteRune(lx.escape())
		default:
			return b.String()
		}
	}
	return b.String()
}

func (lx *lexer) next() (token, error) {
	r := lx.s[lx.pos]
	switch {
	case r == '/' && lx.peek(1) == '*':
		end := strings.Index(string(lx.s[lx.pos+2:]), "*/")
		if end < 0 {
			return token{}, syntaxError("a comment is not closed")
		}
		lx.pos += 2 + len([]rune(string(lx.s[lx.pos+2:])[:end])) + 2
		return token{kind: tSpace}, nil
	case isSpace(r):
		for lx.pos < len(lx.s) && isSpace(lx.s[lx.pos]) {
			lx.pos++
		}
		return token{kind: tSpace}, nil
	case r == '"' || r == '\'':
		lx.pos++
		return lx.str(r)
	case r == '@' && lx.startsIdent(1):
		lx.pos++
		return token{kind: tAtKeyword, value: lx.name()}, nil
	case lx.startsIdent(0):
		n := lx.name()
		if lx.peek(0) != '(' {
			return token{kind: tIdent, value: n}, nil
		}
		lx.pos++
		if strings.EqualFold(n, "url") {
			p := lx.pos
			for p < len(lx.s) && isSpace(lx.s[p]) {
				p++
			}
			if p >= len(lx.s) || (lx.s[p] != '"' && lx.s[p] != '\'') {
				lx.pos = p
				return lx.url()
			}
		}
		return token{kind: tFunction, value: n}, nil
	case r == '\\':
		return token{}, syntaxError("a stray backslash")
	}
	lx.pos++
	return token{kind: tOther, value: string(r)}, nil
}

func (lx *lexer) str(quote rune) (token, error) {
	var b strings.Builder
	for lx.pos < len(lx.s) {
		r := lx.s[lx.pos]
		lx.pos++
		switch {
		case r == quote:
			return token{kind: tString, value: b.String()}, nil
		case r == '\n':
			return token{}, syntaxError("a string is not closed")
		case r == '\\':
			if lx.pos >= len(lx.s) {
				return token{}, syntaxError("a string is not closed")
			}
			if lx.s[lx.pos] == '\n' {
				lx.pos++
				continue
			}
			b.WriteRune(lx.escape())
		default:
			b.WriteRune(r)
		}
	}
	return token{}, syntaxError("a string is not closed")
}

func (lx *lexer) url() (token, error) {
	var b strings.Builder
	for lx.pos < len(lx.s) {
		r := lx.s[lx.pos]
		lx.pos++
		switch {
		case r == ')':
			return token{kind: tURL, value: b.String()}, nil
		case isSpace(r):
			for lx.pos < len(lx.s) && isSpace(lx.s[lx.pos]) {
				lx.pos++
			}
			if lx.peek(0) == ')' {
				lx.pos++
				return token{kind: tURL, value: b.String()}, nil
			}
			return token{}, syntaxError("url() holds more than one path")
		case r == '"' || r == '\'' || r == '(' || r < 0x20 || r == 0x7f:
			return token{}, syntaxError("url() holds a character it cannot")
		case r == '\\':
			if !lx.validEscape(-1) {
				return token{}, syntaxError("url() holds a stray backslash")
			}
			b.WriteRune(lx.escape())
		default:
			b.WriteRune(r)
		}
	}
	return token{}, syntaxError("url() is not closed")
}
