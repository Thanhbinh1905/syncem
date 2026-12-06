package theme

import "fmt"

// Validation error codes. They are part of the theme format: the guide in
// themes/template/README.md lists each one with how to fix it.
const (
	CodeManifest       = "manifest"
	CodeSchema         = "schema"
	CodeMissingFile    = "missing-file"
	CodeFileType       = "file-type"
	CodeScript         = "script"
	CodePath           = "path"
	CodeTooLarge       = "too-large"
	CodeTooMany        = "too-many-files"
	CodeArchive        = "archive"
	CodeIcon           = "icon"
	CodeSVG            = "svg"
	CodeImage          = "image"
	CodeCSSImport      = "css-import"
	CodeCSSExternalURL = "css-external-url"
	CodeCSSURLPath     = "css-url-path"
	CodeCSSURLMissing  = "css-url-missing"
	CodeCSSFunction    = "css-function"
	CodeCSSAtRule      = "css-at-rule"
	CodeCSSProperty    = "css-property"
	CodeCSSSyntax      = "css-syntax"
)

// Error is a theme that breaks a rule of the format.
type Error struct {
	Code   string `json:"code"`
	File   string `json:"file,omitempty"`
	Detail string `json:"detail"`
}

func (e *Error) Error() string {
	if e.File == "" {
		return fmt.Sprintf("%s: %s", e.Code, e.Detail)
	}
	return fmt.Sprintf("%s: %s: %s", e.Code, e.File, e.Detail)
}

func fail(code, file, format string, args ...any) *Error {
	return &Error{Code: code, File: file, Detail: fmt.Sprintf(format, args...)}
}
