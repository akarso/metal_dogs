package storefront_test

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"testing"
	"time"
)

// TestStorefront_Node runs the page's node tests (storefront/test/*.test.js). No npm, no package.json:
// the built-in runner only (Node 22.7+: the .js files are ES modules found by syntax detection, no package.json; CI uses latest 22.x).
func TestStorefront_Node(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatalf("node is required for the storefront tests (Node 22.7+): %v", err)
	}
	// go test caches results by the files this process opens; node's reads are invisible to it.
	// Read every file node uses so an edit under test/ (not embedded) re-runs this test.
	for _, dir := range []string{"test", "js", "css"} {
		err := fs.WalkDir(os.DirFS("."), dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			_, err = os.ReadFile(path)
			return err
		})
		if err != nil {
			t.Fatalf("read %s: %v", dir, err)
		}
	}
	if _, err := os.ReadFile("index.html"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, "--test")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node --test: %v\n%s", err, out)
	}
}
