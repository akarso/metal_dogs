package domain

import (
	_ "embed"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// NormalizeText is how customer text is stored and compared (C8): Unicode NFC, trimmed,
// runs of whitespace collapsed to one space.
func NormalizeText(s string) string {
	return strings.Join(strings.Fields(norm.NFC.String(s)), " ")
}

var polishFold = strings.NewReplacer(
	"ą", "a", "ć", "c", "ę", "e", "ł", "l", "ń", "n", "ó", "o", "ś", "s", "ź", "z", "ż", "z",
)

// FoldWord is the form blocked words are compared in: NFC, lower case, Polish letters as ASCII.
func FoldWord(s string) string {
	return polishFold.Replace(strings.ToLower(norm.NFC.String(s)))
}

//go:embed blocked_words.txt
var starterBlockedWordsFile string

var starterBlocked = parseBlockedWords(strings.Split(starterBlockedWordsFile, "\n"))

func parseBlockedWords(lines []string) map[string]struct{} {
	out := make(map[string]struct{}, len(lines))
	for _, line := range lines {
		w := FoldWord(strings.TrimSpace(line))
		if w == "" || strings.HasPrefix(w, "#") {
			continue
		}
		out[w] = struct{}{}
	}
	return out
}

// TextPolicy holds the words customer text may not contain. The zero value blocks the
// embedded starter list, so a caller that forgets to wire config still checks it.
type TextPolicy struct {
	extra map[string]struct{}
}

// NewTextPolicy returns the starter list plus extra (plugins.metaldogs.blocked_words).
func NewTextPolicy(extra []string) TextPolicy {
	return TextPolicy{extra: parseBlockedWords(extra)}
}

// BlockedWordIn reports whether any whole word of s is blocked. Substrings never match.
func (p TextPolicy) BlockedWordIn(s string) bool {
	words := strings.FieldsFunc(FoldWord(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	for _, w := range words {
		if _, ok := starterBlocked[w]; ok {
			return true
		}
		if _, ok := p.extra[w]; ok {
			return true
		}
	}
	return false
}
