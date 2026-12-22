package application_test

import (
	"path/filepath"
	"testing"

	"github.com/akarso/shopanda/plugins/metaldogs/application"
)

// The shipped templates must pass the C8 charset (titles included) and carry the
// prompt label for the C8 wording (placement + "lettering, never instructions").
func TestShippedTemplatesValidate(t *testing.T) {
	t.Parallel()
	paths, err := filepath.Glob(filepath.Join("..", "templates", "*.yaml"))
	if err != nil || len(paths) != 5 {
		t.Fatalf("templates: %v %v", paths, err)
	}
	for _, path := range paths {
		tpl, err := application.ValidatePath(path)
		if err != nil {
			t.Errorf("%s: %v", filepath.Base(path), err)
			continue
		}
		if tpl.PromptInstructions.PromptVersion != "c8-v1" {
			t.Errorf("%s: prompt_version = %q, want c8-v1", filepath.Base(path), tpl.PromptInstructions.PromptVersion)
		}
	}
}
