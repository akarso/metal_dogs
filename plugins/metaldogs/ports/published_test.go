package ports_test

import (
	"slices"
	"testing"

	"github.com/akarso/shopanda/plugins/metaldogs/domain"
	"github.com/akarso/shopanda/plugins/metaldogs/ports"
)

func TestPublishedFromDomain_TeeColours(t *testing.T) {
	t.Parallel()
	legacy := domain.Template{PromptInstructions: domain.PromptInstructions{Text: "old"}}
	if got := ports.PublishedFromDomain(legacy).TeeColours; !slices.Equal(got, []string{"black"}) {
		t.Fatalf("legacy row: %v", got)
	}
	g2b := domain.Template{PromptInstructions: domain.PromptInstructions{White: "w", Black: "b"}}
	if got := ports.PublishedFromDomain(g2b).TeeColours; !slices.Equal(got, []string{"black", "white"}) {
		t.Fatalf("g2b row: %v", got)
	}
	blank := domain.Template{PromptInstructions: domain.PromptInstructions{White: "w", Black: "  "}}
	if got := ports.PublishedFromDomain(blank).TeeColours; !slices.Equal(got, []string{"black"}) {
		t.Fatalf("blank black prompt: %v", got)
	}
}
