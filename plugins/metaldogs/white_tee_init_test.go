package metaldogs_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/akarso/shopanda/internal/platform/plugin"
	"github.com/akarso/shopanda/plugins/metaldogs/adapters/postgres"
	"github.com/akarso/shopanda/plugins/metaldogs/application"
	"github.com/akarso/shopanda/plugins/metaldogs/ports"
	"github.com/akarso/shopanda/plugins/metaldogs/testutil"
)

// What a customer sees: the mounted template route offers the white tee only when
// plugins.metaldogs.white_tee_enabled is on. It is off by default (C8 review).
func TestInit_TemplateRouteWhiteTeeSetting(t *testing.T) {
	db := testutil.OpenIsolated(t, "white_tee_route")
	cat := &application.TemplateCatalog{Store: postgres.NewTemplateStore(db), IDs: ports.UUIDGenerator{}}
	ctx := context.Background()
	if _, err := cat.LoadDraft(ctx, filepath.Join("templates", "head-front-blackmetal.yaml")); err != nil {
		t.Fatal(err)
	}
	tpl, err := cat.Publish(ctx, "head-front-blackmetal", 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		setting string
		want    []string
	}{
		{"", []string{"black"}},
		{"true", []string{"black", "white"}},
	} {
		app := testApp(t, true)
		app.Bootstrap = &plugin.Bootstrap{DB: db}
		if tc.setting != "" {
			app.Config.Plugins.Extra["metaldogs"]["white_tee_enabled"] = tc.setting
		}
		initMetalDogs(t, app)
		var route plugin.PublicRoute
		for _, r := range app.PublicRoutes() {
			if r.Pattern == "GET /api/customizer/templates/{id}" {
				route = r
			}
		}
		if route.Handler == nil {
			t.Fatal("template route not mounted")
		}
		mux := http.NewServeMux()
		mux.Handle(route.Pattern, route.Handler)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/customizer/templates/"+tpl.ID, nil))
		var body struct {
			TeeColours []string `json:"tee_colours"`
		}
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &body) != nil || !reflect.DeepEqual(body.TeeColours, tc.want) {
			t.Fatalf("setting %q: status=%d body=%s", tc.setting, rec.Code, rec.Body.String())
		}
	}
}
