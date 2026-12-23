package client

import (
	"strings"
	"unicode"
)

const (
	SessionTitleKey   = "title"
	SessionTitleLimit = 100
)

func SessionTitle(text string) string {
	words := strings.FieldsFunc(text, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	})
	title := strings.Join(words, " ")

	runes := []rune(title)
	if len(runes) > SessionTitleLimit {
		return string(runes[:SessionTitleLimit-1]) + "…"
	}

	return title
}
