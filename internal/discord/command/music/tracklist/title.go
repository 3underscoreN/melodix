package tracklist

import "unicode/utf8"

// maxLineBytes caps rendered line length (embed row); long track titles get
// middle ellipsis.
const maxLineBytes = 120

const minTitleRunes = 8

// truncateTitleMiddle shortens s to at most maxRunes runes, inserting "..." in
// the middle when needed.
func truncateTitleMiddle(s string, maxRunes int) string {
	if maxRunes < 1 {
		return ""
	}
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	if maxRunes <= 3 {
		return string(r[:maxRunes])
	}
	inner := maxRunes - 3
	left := inner / 2
	right := inner - left
	return string(r[:left]) + "..." + string(r[len(r)-right:])
}

func fitTitleToLineLimit(title string, build func(string) string) string {
	if len(build(title)) <= maxLineBytes {
		return title
	}
	n := utf8.RuneCountInString(title)
	for max := n; max >= minTitleRunes; max-- {
		short := truncateTitleMiddle(title, max)
		if len(build(short)) <= maxLineBytes {
			return short
		}
	}
	return truncateTitleMiddle(title, minTitleRunes)
}
