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

// FoldWord is the form blocked words are compared in: compatibility-decomposed (fullwidth
// ｆ → f), accents and other combining marks dropped (ą → a, ù → u), lower case, and the
// letters with no decomposition mapped by hand (ł → l, ø → o, æ → ae; see handFolds). A letter or digit keeps
// only the letters and digits of its decomposition (ŀ → l, not l + middle dot), so it can
// never split a word; other characters stay as they are.
func FoldWord(s string) string {
	var b strings.Builder
	for _, orig := range norm.NFC.String(s) {
		keepWordRunesOnly := unicode.IsLetter(orig) || unicode.IsDigit(orig)
		for _, r := range norm.NFKD.String(string(orig)) {
			if unicode.Is(unicode.Mn, r) {
				continue
			}
			if keepWordRunesOnly && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
				continue
			}
			r = unicode.ToLower(r)
			if plain, ok := handFolds[r]; ok {
				b.WriteString(plain)
				continue
			}
			b.WriteRune(r)
		}
	}
	return b.String()
}

// handFolds are the letters the charsets accept that have no decomposition (strokes,
// ligatures, old letters), mapped to the plain letters they read as on a print: kurwø,
// pierđole and cħuj must match their entries. TestCharsetLettersFoldToPlainLatin fails on
// any accepted letter missing here.
var handFolds = map[rune]string{
	'ł': "l", 'ı': "i", 'ø': "o", 'đ': "d", 'ð': "d", 'ħ': "h", 'ŧ': "t", 'ŋ': "n",
	'æ': "ae", 'œ': "oe", 'ß': "ss", 'þ': "th",
}

func splitWords(s string) []string {
	return strings.FieldsFunc(FoldWord(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

//go:embed blocked_words.txt
var starterBlockedWordsFile string

var starterBlocked = parseBlockedWords(strings.Split(starterBlockedWordsFile, "\n"))

// blockedList holds single words, and phrases (entries of several words) matched as
// consecutive words.
type blockedList struct {
	words   map[string]struct{}
	phrases [][]string
}

func parseBlockedWords(lines []string) blockedList {
	out := blockedList{words: make(map[string]struct{}, len(lines))}
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		switch ws := splitWords(line); len(ws) {
		case 0:
		case 1:
			out.words[ws[0]] = struct{}{}
		default:
			out.phrases = append(out.phrases, ws)
		}
	}
	return out
}

func (l blockedList) matches(words []string) bool {
	for i, w := range words {
		if _, ok := l.words[w]; ok {
			return true
		}
		for _, ph := range l.phrases {
			if i+len(ph) <= len(words) && equalWords(words[i:i+len(ph)], ph) {
				return true
			}
		}
	}
	return false
}

func equalWords(a, b []string) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TextPolicy holds the words customer text may not contain. The zero value blocks the
// embedded starter list, so a caller that forgets to wire config still checks it.
type TextPolicy struct {
	extra blockedList
}

// NewTextPolicy returns the starter list plus extra (plugins.metaldogs.blocked_words).
// An entry of several words blocks that phrase.
func NewTextPolicy(extra []string) TextPolicy {
	return TextPolicy{extra: parseBlockedWords(extra)}
}

// BlockedWordIn reports whether s contains a blocked word or phrase, as whole words.
// Substrings never match.
func (p TextPolicy) BlockedWordIn(s string) bool {
	words := splitWords(s)
	return starterBlocked.matches(words) || p.extra.matches(words)
}
