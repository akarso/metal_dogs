package metaldogs_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/akarso/shopanda/internal/platform/plugin"
	"github.com/akarso/shopanda/plugins/metaldogs/adapters/postgres"
	"github.com/akarso/shopanda/plugins/metaldogs/application"
	"github.com/akarso/shopanda/plugins/metaldogs/ports"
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

// What a customer hits: the mounted create route refuses a config-only word. Texts are
// checked before the upload, so no upload is needed.
func TestInit_CreateRouteRefusesConfigWord(t *testing.T) {
	db := testutil.OpenIsolated(t, "text_policy_route")
	cat := &application.TemplateCatalog{Store: postgres.NewTemplateStore(db), IDs: ports.UUIDGenerator{}}
	ctx := context.Background()
	if _, err := cat.LoadDraft(ctx, filepath.Join("templates", "head-front-blackmetal.yaml")); err != nil {
		t.Fatal(err)
	}
	tpl, err := cat.Publish(ctx, "head-front-blackmetal", 0)
	if err != nil {
		t.Fatal(err)
	}
	app := testApp(t, true)
	app.Bootstrap = &plugin.Bootstrap{DB: db}
	app.Config.Plugins.Extra["metaldogs"]["blocked_words"] = "azor"
	initMetalDogs(t, app)
	var route plugin.PublicRoute
	for _, r := range app.PublicRoutes() {
		if r.Pattern == "POST /api/customizer/designs" {
			route = r
		}
	}
	if route.Handler == nil {
		t.Fatal("create route not mounted")
	}
	mux := http.NewServeMux()
	mux.Handle(route.Pattern, route.Handler)
	body := `{"template_id":"` + tpl.ID + `","upload_id":"dddddddd-dddd-4ddd-8ddd-dddddddddddd",` +
		`"texts":{"dog_name":"Azor","bottom_title":"` + tpl.TextFields.Editable[1].Options[0] + `"}}`
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/customizer/designs", strings.NewReader(body)))
	if rec.Code != http.StatusUnprocessableEntity ||
		strings.TrimSpace(rec.Body.String()) != `{"error":"invalid_texts","field":"dog_name","reason":"blocked_word"}` {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
