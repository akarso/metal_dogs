package storefront_test

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/akarso/shopanda/storefront"
)

func TestFiles_HasIndex(t *testing.T) {
	t.Parallel()
	raw, err := fs.ReadFile(storefront.Files, "index.html")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `<html lang="pl">`) {
		t.Fatalf("index.html = %q", raw)
	}
}
