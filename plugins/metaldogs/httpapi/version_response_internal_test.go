package httpapi

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/akarso/shopanda/plugins/metaldogs/application"
)

// Approved-version DTO shows the tee colour; a version approved before C8 has none (null).
func TestVersionResponse_TeeColour(t *testing.T) {
	t.Parallel()
	for tee, want := range map[string]string{"white": `"tee_colour":"white"`, "": `"tee_colour":null`} {
		raw, err := json.Marshal(toVersionResponse(application.VersionView{ID: "v", TeeColour: tee}))
		if err != nil || !strings.Contains(string(raw), want) {
			t.Fatalf("%q: %s %v", tee, raw, err)
		}
	}
}
