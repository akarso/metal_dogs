package metaldogs_test

import (
	"testing"

	"github.com/akarso/shopanda/internal/platform/plugin"
	"github.com/akarso/shopanda/plugins/metaldogs/testutil"
)

// PR #76 review: Init gives design and generate one policy built from config, so a
// config-only word is refused at create/PATCH and at generate alike.
func TestInit_ConfigBlockedWordsReachBothServices(t *testing.T) {
	db := testutil.OpenIsolated(t, "text_policy_init")
	app := testApp(t, true)
	app.Bootstrap = &plugin.Bootstrap{DB: db}
	app.Config.Plugins.Extra["metaldogs"]["blocked_words"] = "azor, zly pies"
	p := initMetalDogs(t, app)
	design, generate, ok := p.TextPoliciesForTest()
	if !ok {
		t.Fatal("design and generate services must be built with a DB")
	}
	for name, pol := range map[string]interface{ BlockedWordIn(string) bool }{"design": design, "generate": generate} {
		if !pol.BlockedWordIn("Azor") || !pol.BlockedWordIn("Zły  pies") || !pol.BlockedWordIn("kurwa") {
			t.Errorf("%s: config words and starter list must both be blocked", name)
		}
	}
}
