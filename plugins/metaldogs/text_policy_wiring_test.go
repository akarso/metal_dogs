package metaldogs

import (
	"testing"

	"github.com/akarso/shopanda/plugins/metaldogs/application"
	"github.com/akarso/shopanda/plugins/metaldogs/domain"
)

// Review fix: one policy from settings reaches both the design and the generate service,
// so a config-only word is refused at create/patch and at generate alike.
func TestApplyTextPolicy_SharesConfigWords(t *testing.T) {
	t.Parallel()
	settings, err := SettingsFrom(func(key string) string {
		if key == "plugins.metaldogs.blocked_words" {
			return "azor"
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	p := &Plugin{designs: &application.DesignService{}, generate: &application.GenerateService{}}
	p.applyTextPolicy(textPolicyFrom(settings))
	if !p.designs.TextPolicy.BlockedWordIn("Azor") || !p.generate.TextPolicy.BlockedWordIn("Azor") {
		t.Fatal("config word must reach both services")
	}
	if !p.generate.TextPolicy.BlockedWordIn("kurwa") {
		t.Fatal("starter list must stay")
	}
	// Services absent (no DB) is not a panic.
	(&Plugin{}).applyTextPolicy(domain.TextPolicy{})
}
