// Package roomname is how a nickname becomes the DNS name its person answers to in their rooms,
// shared by the client, which answers it, and provisiond, which says whose it is.
package roomname

import "strings"

// Domain is the suffix room names resolve under.
const Domain = "shade"

// Of is the whole name, rafa.shade, or empty for a nickname without a Label.
func Of(nickname string) string {
	if label := Label(nickname); label != "" {
		return label + "." + Domain
	}
	return ""
}

// Label is the nickname in lowercase ASCII, accents dropped, spaces as hyphens; empty when
// nothing is left.
func Label(nickname string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(nickname)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '_' || r == '.':
			if s := b.String(); s != "" && !strings.HasSuffix(s, "-") {
				b.WriteByte('-')
			}
		default:
			if base, ok := unaccented[r]; ok {
				b.WriteRune(base)
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

var unaccented = map[rune]rune{
	'á': 'a', 'à': 'a', 'â': 'a', 'ã': 'a', 'ä': 'a',
	'é': 'e', 'è': 'e', 'ê': 'e', 'ë': 'e',
	'í': 'i', 'ì': 'i', 'î': 'i', 'ï': 'i',
	'ó': 'o', 'ò': 'o', 'ô': 'o', 'õ': 'o', 'ö': 'o',
	'ú': 'u', 'ù': 'u', 'û': 'u', 'ü': 'u',
	'ç': 'c', 'ñ': 'n',
}
