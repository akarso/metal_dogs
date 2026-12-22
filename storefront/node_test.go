package storefront_test

import (
	"context"
	"os/exec"
	"testing"
	"time"
)

// TestStorefront_Node runs the page's node tests (storefront/test/*.test.js). No npm, no package.json:
// the built-in runner only (Node 22+, same as CI).
func TestStorefront_Node(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatalf("node is required for the storefront tests (Node 22+): %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, "--test")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node --test: %v\n%s", err, out)
	}
}
