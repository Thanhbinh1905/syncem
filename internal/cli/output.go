package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// printer writes the compact, line-oriented format agents read cheaply:
// `key: value` pairs, `name[N]{cols}:` tables and a trailing `help[N]:` block.
type printer struct {
	w io.Writer
}

func (p printer) kv(key string, value any) {
	v := fmt.Sprint(value)
	if strings.ContainsAny(v, "\n\r") || strings.TrimSpace(v) != v {
		v = strconv.Quote(v)
	}
	fmt.Fprintf(p.w, "%s: %s\n", key, v)
}

func (p printer) list(name string, items []string) {
	if len(items) == 0 {
		fmt.Fprintf(p.w, "%s: none\n", name)
		return
	}
	q := make([]string, len(items))
	for i, it := range items {
		q[i] = quote(it)
	}
	fmt.Fprintf(p.w, "%s[%d]: %s\n", name, len(items), strings.Join(q, ","))
}

func (p printer) table(name string, cols []string, rows [][]string) {
	if len(rows) == 0 {
		fmt.Fprintf(p.w, "%s: none\n", name)
		return
	}
	fmt.Fprintf(p.w, "%s[%d]{%s}:\n", name, len(rows), strings.Join(cols, ","))
	for _, r := range rows {
		q := make([]string, len(r))
		for i, c := range r {
			q[i] = quote(c)
		}
		fmt.Fprintf(p.w, "  %s\n", strings.Join(q, ","))
	}
}

func (p printer) help(lines ...string) {
	if len(lines) == 0 {
		return
	}
	fmt.Fprintf(p.w, "help[%d]:\n", len(lines))
	for _, l := range lines {
		fmt.Fprintf(p.w, "  %s\n", l)
	}
}

func writeJSON(w io.Writer, v any) {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

// quote wraps a value in double quotes when it would be ambiguous bare.
func quote(s string) string {
	if s == "" {
		return ""
	}
	if strings.ContainsAny(s, ",\"\n\r\t") || strings.TrimSpace(s) != s {
		return strconv.Quote(s)
	}
	return s
}

func humanSize(n int64) string {
	if n < 1024 {
		return strconv.FormatInt(n, 10) + " B"
	}
	units := []string{"KB", "MB", "GB", "TB"}
	f := float64(n)
	i := -1
	for f >= 1024 && i < len(units)-1 {
		f /= 1024
		i++
	}
	if f < 10 {
		return strconv.FormatFloat(f, 'f', 1, 64) + " " + units[i]
	}
	return strconv.FormatFloat(f, 'f', 0, 64) + " " + units[i]
}

func stamp(t time.Time) string { return t.Local().Format("2006-01-02 15:04") }

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}
