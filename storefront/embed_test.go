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

func TestFiles_HasPageAssets(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"css/customizer.css", "js/main.js", "js/api.js", "js/catalog.js", "js/state.js", "js/copy.pl.js"} {
		if _, err := fs.Stat(storefront.Files, name); err != nil {
			t.Fatalf("%s not embedded: %v", name, err)
		}
	}
	for _, name := range []string{"test", "test/catalog.test.js", "README.md", "embed.go", "node_test.go"} {
		if _, err := fs.Stat(storefront.Files, name); err == nil {
			t.Fatalf("%s must not be embedded", name)
		}
	}
}
