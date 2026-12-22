package domain_test

import (
	"testing"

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
