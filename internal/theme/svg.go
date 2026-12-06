package theme

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"slices"
	"strings"
)

// SVG files are images to syncem, but a browser runs scripts in an SVG opened
// on its own, so only plain drawing passes.
var svgElements = []string{
	"svg", "g", "path", "rect", "circle", "ellipse", "line", "polyline", "polygon",
	"defs", "symbol", "use", "title", "desc", "metadata", "style", "text", "tspan", "textPath",
	"linearGradient", "radialGradient", "stop", "pattern", "clipPath", "mask", "marker",
	"filter", "feBlend", "feColorMatrix", "feComponentTransfer", "feComposite", "feFlood",
	"feFuncA", "feFuncB", "feFuncG", "feFuncR", "feGaussianBlur", "feMerge", "feMergeNode",
	"feMorphology", "feOffset", "feTile", "feTurbulence", "feDropShadow",
}

// svgPaint lists the attributes a browser reads as CSS values that may hold url().
var svgPaint = []string{
	"fill", "stroke", "filter", "clip-path", "mask", "marker", "marker-start", "marker-mid", "marker-end", "cursor",
}

func checkSVG(file string, b []byte) error {
	dec := xml.NewDecoder(bytes.NewReader(b))
	dec.Strict = true
	depth, root := 0, false
	inStyle := false
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fail(CodeSVG, file, "not well-formed XML: %s", err.Error())
		}
		switch t := tok.(type) {
		case xml.Directive:
			if bytes.Contains(t, []byte("[")) || bytes.Contains(bytes.ToUpper(t), []byte("ENTITY")) {
				return fail(CodeSVG, file, "DOCTYPE declarations with entities are not allowed")
			}
		case xml.ProcInst:
			if t.Target != "xml" {
				return fail(CodeSVG, file, "processing instruction <?%s?> is not allowed", t.Target)
			}
		case xml.StartElement:
			if depth == 0 {
				if t.Name.Local != "svg" {
					return fail(CodeSVG, file, "the root element must be <svg>")
				}
				root = true
			}
			depth++
			if !slices.Contains(svgElements, t.Name.Local) || (t.Name.Space != "" && t.Name.Space != "http://www.w3.org/2000/svg") {
				return fail(CodeSVG, file, "<%s> is not allowed", t.Name.Local)
			}
			for _, a := range t.Attr {
				name := strings.ToLower(a.Name.Local)
				switch {
				case strings.HasPrefix(name, "on"):
					return fail(CodeSVG, file, "event attribute %s is not allowed", a.Name.Local)
				case name == "href" && !strings.HasPrefix(strings.TrimSpace(a.Value), "#"):
					return fail(CodeSVG, file, "links may only point inside the file (#id)")
				case name == "style" || slices.Contains(svgPaint, name):
					if err := checkSVGStyle(file, a.Value); err != nil {
						return err
					}
				case strings.Contains(strings.ToLower(a.Value), "url("):
					return fail(CodeSVG, file, "url() is not allowed in %s", a.Name.Local)
				}
			}
			inStyle = t.Name.Local == "style"
		case xml.CharData:
			if inStyle {
				if err := checkSVGStyle(file, string(t)); err != nil {
					return err
				}
			}
		case xml.EndElement:
			depth--
			inStyle = false
		}
	}
	if !root {
		return fail(CodeSVG, file, "no <svg> element")
	}
	return nil
}

// checkSVGStyle allows url() only to fragments of the same file.
func checkSVGStyle(file, css string) error {
	toks, err := tokenize(css)
	if err != nil {
		return fail(CodeSVG, file, "style: %s", err.Error())
	}
	for i, t := range toks {
		switch {
		case t.kind == tAtKeyword && !slices.Contains(allowedAtRules, strings.ToLower(t.value)):
			return fail(CodeSVG, file, "@%s is not allowed in SVG styles", t.value)
		case t.kind == tURL && !strings.HasPrefix(strings.TrimSpace(t.value), "#"):
			return fail(CodeSVG, file, "url() in SVG styles may only point inside the file (#id)")
		case t.kind == tFunction && strings.EqualFold(t.value, "url"):
			if i+1 >= len(toks) || toks[i+1].kind != tString || !strings.HasPrefix(toks[i+1].value, "#") {
				return fail(CodeSVG, file, "url() in SVG styles may only point inside the file (#id)")
			}
		case t.kind == tFunction && slices.Contains(deniedFunctions, strings.ToLower(t.value)):
			return fail(CodeSVG, file, "%s() is not allowed", t.value)
		}
	}
	return nil
}
