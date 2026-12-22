package metaldogs_test

import (
	"io"
	"testing"
	"testing/fstest"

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
		_ = reg.InitAll(app)
		got := customizerPatterns(app)
		if got[metaldogs.CustomizerPageRoute] || got[metaldogs.CustomizerAssetsRoute] {
			t.Fatalf("routes = %v, want none when disabled", got)
		}
	})
}
