package domain_test

import (
	"testing"
	"unicode"

	"github.com/akarso/shopanda/plugins/metaldogs/domain"
)

func TestNormalizeText(t *testing.T) {
	t.Parallel()
	if got := domain.NormalizeText("  Kult\t Ciemnej  Budy "); got != "Kult Ciemnej Budy" {
		t.Fatalf("got %q", got)
	}
	if got := domain.NormalizeText("ą"); got != "ą" {
		t.Fatalf("NFD ą not composed: %q", got)
	}
}

func TestTextPolicy_BlockedWordIn(t *testing.T) {
	t.Parallel()
	var starter domain.TextPolicy
	for s, want := range map[string]bool{
		"KURWĄ!":            true,
		"ty kurwa":          true,
		"Kult Ciemnej Budy": false,
	} {
		if got := starter.BlockedWordIn(s); got != want {
			t.Fatalf("zero policy %q = %v, want %v", s, got, want)
		}
	}
	extra := domain.NewTextPolicy([]string{"shit", "Bęc"})
	for s, want := range map[string]bool{
		"shitake":   false, // substrings never match
		"holy Shit": true,
		"bec":       true, // extra words fold too
		"ty kurwa":  true, // starter list stays
	} {
		if got := extra.BlockedWordIn(s); got != want {
			t.Fatalf("extra policy %q = %v, want %v", s, got, want)
		}
	}
}

func TestFoldWord(t *testing.T) {
	t.Parallel()
	if got := domain.FoldWord("ŻÓŁĆ Ęą Ńś Ź"); got != "zolc ea ns z" {
		t.Fatalf("got %q", got)
	}
}

// Review fix: any accented, fullwidth or dotless form of a listed word is the same word.
func TestTextPolicy_BlockedWordIn_LatinLookalikes(t *testing.T) {
	t.Parallel()
	var starter domain.TextPolicy
	for _, s := range []string{"fùck", "ｆｕｃｋ", "shıt", "Kürwa", "KURWĄ"} {
		if !starter.BlockedWordIn(s) {
			t.Fatalf("%q must be blocked", s)
		}
	}
	if starter.BlockedWordIn("Kult Ciemnej Budy") {
		t.Fatal("clean title blocked")
	}
}

// Review fix: a multi-word config entry blocks that phrase (consecutive words), not nothing.
func TestTextPolicy_BlockedPhrase(t *testing.T) {
	t.Parallel()
	p := domain.NewTextPolicy([]string{"zły pies"})
	for s, want := range map[string]bool{
		"Zly  pies!":        true,
		"to zły pies tutaj": true,
		"zły kot":           false,
		"pies zły":          false,
	} {
		if got := p.BlockedWordIn(s); got != want {
			t.Fatalf("%q = %v, want %v", s, got, want)
		}
	}
}

// PR #76 re-review: ŀ (L with middle dot) decomposes to l + U+00B7, which is punctuation;
// it must not split a blocked word in two.
func TestBlockedWordIn_MiddleDotL(t *testing.T) {
	t.Parallel()
	for _, s := range []string{"pierdo\u0140e", "PIERDO\u013FE", "spierda\u0140aj", "SPIERDA\u013FAJ"} {
		if !(domain.TextPolicy{}).BlockedWordIn(s) {
			t.Errorf("%q must be blocked", s)
		}
	}
}

// Every letter a charset accepts folds to plain a–z, so a lookalike (ø for o, ħ for h)
// can never get a blocked word past the list. Fails on any letter added to a charset
// without a fold. Bound: the charsets end at U+017F; widen 0x2FFF if they ever grow.
func TestCharsetLettersFoldToPlainLatin(t *testing.T) {
	t.Parallel()
	for _, cs := range []string{"", "latin", "latin_polish"} {
		for r := rune(0); r <= 0x2FFF; r++ {
			if !unicode.IsLetter(r) || domain.ValidateTextCharset(string(r), cs) != nil {
				continue
			}
			folded := domain.FoldWord(string(r))
			if folded == "" {
				t.Errorf("charset %q: %U folds to nothing", cs, r)
			}
			for _, f := range folded {
				if f < 'a' || f > 'z' {
					t.Errorf("charset %q: %U folds to %q, not plain a-z", cs, r, folded)
					break
				}
			}
		}
	}
}

// PR #76 re-review 2: letters with a stroke or ligatures have no decomposition.
func TestBlockedWordIn_StrokeLetters(t *testing.T) {
	t.Parallel()
	for _, s := range []string{
		"pierdøle", "PIERDØLE", "kurwø", "ciøta", "pierđole", "PIERĐOLE", "pierðole",
		"cħuj", "CĦUJ", "sħit", "SĦIT", "kuŧas", "KUŦAS",
	} {
		if !(domain.TextPolicy{}).BlockedWordIn(s) {
			t.Errorf("%q must be blocked", s)
		}
	}
}

func TestFoldWord_StrokeLettersAndLigatures(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"Søren": "soren", "Đorđe": "dorde", "Ærø": "aero", "Œuvre": "oeuvre",
		"Straße": "strasse", "Þór": "thor", "Ŋ": "n", "Ħ": "h", "Ŧ": "t", "ð": "d",
	} {
		if got := domain.FoldWord(in); got != want {
			t.Errorf("FoldWord(%q) = %q, want %q", in, got, want)
		}
	}
}
