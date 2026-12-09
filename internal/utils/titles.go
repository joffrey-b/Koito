package utils

import (
	"regexp"
	"strings"
)

// Featured-artist credits in a track title: "(Ft. X)", "(feat. X (of Y))", "[featuring X]",
// anywhere in the title, or "feat. X" / "ft. X" / "featuring X" at its end. Without brackets, the
// short forms need their period, so that words such as "Feat" ("A Feat Of Strength") aren't taken
// for credits. "with" is left out: it starts genuine subtitles too, such as "(With Strings)".
var (
	bracketedCredit = regexp.MustCompile(`(?i)\s*\(\s*(?:ft|feat|featuring)\b\.?((?:[^()]|\([^()]*\))*)\)|\s*\[\s*(?:ft|feat|featuring)\b\.?([^\[\]]*)\]`)
	trailingCredit  = regexp.MustCompile(`(?i)\s+(?:ft\.|feat\.|featuring)\s+([^\(\[]+?)(\s*[\(\[].*)?$`)
	creditSeparator = regexp.MustCompile(`(?i)\s*(?:,|&|/|\s+and\s+)\s*`)
	spaces          = regexp.MustCompile(`\s+`)
)

// SplitFeaturing separates a track title from its featured-artist credits: "Kundalini (Ft. The
// Pretty Wild)" gives "Kundalini" and ["the pretty wild"]; "Paper Heart (Ft. Matt McAndrew)
// (Live)" gives "Paper Heart (Live)" and ["matt mcandrew"]. Names are in lower case; a title
// without a credit gives no names.
func SplitFeaturing(title string) (base string, featured []string) {
	title = strings.TrimSpace(spaces.ReplaceAllString(title, " "))
	var credits []string
	base = bracketedCredit.ReplaceAllStringFunc(title, func(m string) string {
		sub := bracketedCredit.FindStringSubmatch(m)
		credits = append(credits, sub[1]+sub[2])
		return ""
	})
	if sub := trailingCredit.FindStringSubmatch(base); sub != nil {
		// "Song feat. X (Live)": the credit ends where a version note in brackets starts.
		credits = append(credits, sub[1])
		base = base[:len(base)-len(sub[0])] + sub[2]
	}
	base = strings.TrimSpace(spaces.ReplaceAllString(base, " "))
	if base == "" {
		return title, nil // nothing but a credit: left as it is
	}
	for _, c := range credits {
		featured = append(featured, SplitCreditNames(c)...)
	}
	return base, featured
}

// SplitCreditNames splits a credit into names, in lower case, the way SplitFeaturing does: "A & B,
// C and D" gives ["a", "b", "c", "d"]. Artist names compared with credits go through it too, so
// that "Simon & Garfunkel" compares the same way on both sides.
func SplitCreditNames(credit string) []string {
	var names []string
	for _, name := range creditSeparator.Split(credit, -1) {
		if name = strings.ToLower(strings.TrimSpace(spaces.ReplaceAllString(name, " "))); name != "" {
			names = append(names, name)
		}
	}
	return names
}
