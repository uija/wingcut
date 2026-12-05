// Package filename turns user given names into safe file names.
package filename

import (
	"strings"
	"unicode"
)

// Base turns name into a lower case file name without extension, made of
// ASCII letters, digits and dashes. An empty result becomes fallback.
func Base(name, fallback string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteRune('-')
			dash = true
		}
	}
	base := strings.TrimSuffix(b.String(), "-")
	if base == "" {
		base = fallback
	}
	return base
}
