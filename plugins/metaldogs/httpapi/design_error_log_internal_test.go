package httpapi

import (
	"bytes"
	"errors"
	"log"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/akarso/shopanda/plugins/metaldogs/application"
)

// An unavailable answer with a cause (a cart failure, say) is logged even without a job id,
// so an operator can tell why add-to-cart answered 503.
func TestWriteDesignError_LogsUnavailableCause(t *testing.T) {
	var buf bytes.Buffer
	prev, prevFlags := log.Writer(), log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(0)
	t.Cleanup(func() { log.SetOutput(prev); log.SetFlags(prevFlags) })

	rec := httptest.NewRecorder()
	writeDesignError(rec, &application.DesignError{Code: application.DesignErrUnavailable, Message: "cart unavailable", Cause: errors.New("cart not found")})
	if rec.Code != 503 {
		t.Fatalf("status=%d", rec.Code)
	}
	if got := buf.String(); !strings.Contains(got, "metaldogs.design.error") || !strings.Contains(got, "cart not found") {
		t.Fatalf("log = %q", got)
	}

	buf.Reset()
	writeDesignError(httptest.NewRecorder(), &application.DesignError{Code: application.DesignErrUnavailable, Message: "cart unavailable"})
	if buf.Len() != 0 {
		t.Fatalf("no cause, no job: logged %q", buf.String())
	}
}
