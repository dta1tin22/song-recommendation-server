package catalog

import (
	"strings"
	"unicode"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// normalizeText mirrors how tracks.norm_title and tracks.norm_artist are stored,
// so a search term can be compared with them directly: NFKC, case folding, every
// rune that is not a letter, number or underscore turned into a space, and runs
// of spaces collapsed. Diacritics are kept.
func normalizeText(s string) string {
	mapped := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_' {
			return r
		}
		return ' '
	}, cases.Fold().String(norm.NFKC.String(s)))

	return strings.Join(strings.Fields(mapped), " ")
}
