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
