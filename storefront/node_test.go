package storefront_test

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"strings"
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
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, node, "--version").Output()
	if err != nil {
		t.Fatalf("node --version: %v", err)
	}
	version := strings.TrimSpace(string(out))
	ok, err := nodeAtLeast(version, 22, 7)
	if err != nil {
		t.Fatalf("cannot check the node version: %v", err)
	}
	if !ok {
		t.Fatalf("node %s found; the storefront tests need Node 22.7+ (ES module syntax detection, no package.json)", version)
	}
	// go test caches results by the files this process opens; node's reads are invisible to it.
	// Read every file node uses so an edit under test/ (not embedded) re-runs this test.
	for _, dir := range []string{"test", "js", "css", "e2e"} {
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
	cmd := exec.CommandContext(ctx, node, "--test")
	out, err = cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node --test: %v\n%s", err, out)
	}
}

// nodeAtLeast reports whether a `node --version` string ("v22.7.0") is at least major.minor.
func nodeAtLeast(version string, major, minor int) (bool, error) {
	var gotMajor, gotMinor, patch int
	if _, err := fmt.Sscanf(version, "v%d.%d.%d", &gotMajor, &gotMinor, &patch); err != nil {
		return false, fmt.Errorf("unrecognised node version %q", version)
	}
	if gotMajor != major {
		return gotMajor > major, nil
	}
	return gotMinor >= minor, nil
}

func TestNodeAtLeast(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		version string
		want    bool
		wantErr bool
	}{
		{"v22.7.0", true, false},
		{"v22.23.5", true, false},
		{"v24.18.1", true, false},
		{"v22.6.9", false, false},
		{"v20.19.0", false, false},
		{"nonsense", false, true},
	} {
		got, err := nodeAtLeast(tc.version, 22, 7)
		if got != tc.want || (err != nil) != tc.wantErr {
			t.Fatalf("nodeAtLeast(%q) = %v, %v", tc.version, got, err)
		}
	}
}
