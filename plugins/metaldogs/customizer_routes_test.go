package metaldogs_test

import (
	"bytes"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/akarso/shopanda/internal/domain/rbac"
	"github.com/akarso/shopanda/internal/platform/config"
	"github.com/akarso/shopanda/internal/platform/event"
	"github.com/akarso/shopanda/internal/platform/logger"
	"github.com/akarso/shopanda/internal/platform/plugin"
	"github.com/akarso/shopanda/pkg/pluginsdk"
	"github.com/akarso/shopanda/plugins/metaldogs"
)

func customizerPatterns(app *plugin.App) map[string]bool {
	out := map[string]bool{}
	for _, r := range app.PublicRoutes() {
		out[r.Pattern] = true
	}
	return out
}

func TestCustomizerRoutes_Registration(t *testing.T) {
	t.Parallel()
	files := fstest.MapFS{"index.html": {Data: []byte("<html lang=\"pl\"></html>")}}

	t.Run("with files", func(t *testing.T) {
		t.Parallel()
		app := testApp(t, true)
		initMetalDogsWith(t, app, metaldogs.WithCustomizerFiles(files))
		got := customizerPatterns(app)
		if !got[metaldogs.CustomizerPageRoute] || !got[metaldogs.CustomizerAssetsRoute] {
			t.Fatalf("routes = %v, want page + assets", got)
		}
		// Gated responses must never be cached: the page route's NoCache prefix covers the assets.
		if prefixes := plugin.NoCachePathPrefixes(app.PublicRoutes()); !slices.Contains(prefixes, "/customize") {
			t.Fatalf("NoCache prefixes = %v, want /customize", prefixes)
		}
	})
	t.Run("without files", func(t *testing.T) {
		t.Parallel()
		app := testApp(t, true)
		initMetalDogs(t, app)
		got := customizerPatterns(app)
		if got[metaldogs.CustomizerPageRoute] || got[metaldogs.CustomizerAssetsRoute] {
			t.Fatalf("routes = %v, want no page routes", got)
		}
	})
	t.Run("disabled", func(t *testing.T) {
		t.Parallel()
		app := testApp(t, false)
		reg := plugin.NewRegistry(logger.NewWithWriter(io.Discard, "error"))
		reg.Register(pluginsdk.Adapt(metaldogs.New(metaldogs.WithCustomizerFiles(files))))
		// A disabled plugin refuses Init; nothing else may fail.
		if summary := reg.InitAll(app); summary.Initialized != 0 || summary.Failed != 1 || summary.MigrateFailed != 0 {
			t.Fatalf("InitAll summary = %+v, want the disabled refusal only", summary)
		}
		got := customizerPatterns(app)
		if got[metaldogs.CustomizerPageRoute] || got[metaldogs.CustomizerAssetsRoute] {
			t.Fatalf("routes = %v, want none when disabled", got)
		}
	})
}

// A bad preview setting closes the page only; the rest of the plugin (API, cart, jobs) stays up.
func TestCustomizerRoutes_BadSettingClosesPageOnly(t *testing.T) {
	t.Parallel()
	files := fstest.MapFS{"index.html": {Data: []byte("x")}}
	short := strings.Repeat("s", 31)
	for name, extra := range map[string]map[string]string{
		"short token":  {"customizer_preview_token": short},
		"unsafe token": {"customizer_preview_token": strings.Repeat("a", 31) + "+"},
		"bad public":   {"customizer_public": "maybe"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var buf bytes.Buffer
			log := logger.NewWithWriter(&buf, "warn")
			app := &plugin.App{
				Logger: log,
				Bus:    event.NewBus(log),
				Config: &config.Config{Plugins: metalDogsPlugins(true, extra)},
			}
			app.RegisterMediaStorage(&fakeSigned{})
			app.SetPermissionRegistry(rbac.NewRegistry())
			initMetalDogsWith(t, app, metaldogs.WithCustomizerFiles(files))
			got := customizerPatterns(app)
			if got[metaldogs.CustomizerPageRoute] || got[metaldogs.CustomizerAssetsRoute] {
				t.Fatalf("routes = %v, want page closed", got)
			}
			if !got["GET /api/customizer/enabled"] || !got["POST /api/customizer/designs/{id}/add-to-cart"] {
				t.Fatalf("routes = %v, want the customizer API kept", got)
			}
			if !strings.Contains(buf.String(), "metaldogs.customizer_page.disabled") {
				t.Fatalf("log = %q, want metaldogs.customizer_page.disabled", buf.String())
			}
			if tok := extra["customizer_preview_token"]; tok != "" && strings.Contains(buf.String(), tok) {
				t.Fatal("log leaks the preview token")
			}
		})
	}
}
