package control

import "strings"

// SanitizeNodeName converts a machine name to a DNS label.
func SanitizeNodeName(name string) string {
	var b strings.Builder
	separator := false
	for _, r := range strings.ToLower(name) {
		valid := r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-'
		if b.Len() == 0 && r == '-' {
			continue
		}
		if valid {
			b.WriteRune(r)
			separator = false
		} else if !separator && b.Len() > 0 {
			b.WriteByte('-')
			separator = true
		}
		if b.Len() == 63 {
			break
		}
	}
	if label := strings.Trim(b.String(), "-"); label != "" {
		return label
	}
	return "node"
}
