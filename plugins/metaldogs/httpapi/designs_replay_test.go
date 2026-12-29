package httpapi_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/akarso/shopanda/plugins/metaldogs/domain"
	"github.com/akarso/shopanda/plugins/metaldogs/httpapi"
)

func TestDesigns_Create_RetryWithClientTokenReturnsTheDesign(t *testing.T) {
	t.Parallel()
	tplID := "aaaaaaaa-bbbb-4ccc-8ddd-3333333333c3"
	uploadID := "aaaaaaaa-bbbb-4ccc-8ddd-4444444444c3"
	svc, _ := designSvc(t, tplID, uploadID, domain.TemplatePublished)
	h := httpapi.CreateDesign(svc)
	token := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	post := func(tok string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]any{
			"template_id": tplID, "upload_id": uploadID,
			"texts": map[string]string{"dog_name": "Burek"}, "owner_token": tok,
		})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/customizer/designs", bytes.NewReader(body)))
		return rec
	}
	decode := func(rec *httptest.ResponseRecorder) httpapi.DesignResponse {
		var d httpapi.DesignResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
			t.Fatal(err)
		}
		return d
	}

	// The token is a bearer secret: no answer echoes a refused one.
	padded := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 31))
	if rec := post(padded); rec.Code != http.StatusBadRequest || strings.Contains(rec.Body.String(), padded) {
		t.Fatalf("malformed token: %d %s", rec.Code, rec.Body.String())
	}
	first := post(token)
	if first.Code != http.StatusCreated {
		t.Fatalf("create %d %s", first.Code, first.Body.String())
	}
	created := decode(first)
	if created.OwnerToken != token {
		t.Fatalf("owner_token %q, want the client's", created.OwnerToken)
	}
	again := post(token)
	if again.Code != http.StatusOK {
		t.Fatalf("retry %d %s", again.Code, again.Body.String())
	}
	if replay := decode(again); replay.ID != created.ID || replay.OwnerToken != token {
		t.Fatalf("replay %+v, want %s", replay, created.ID)
	}
	other := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{8}, 32))
	// The page resends the photo on exactly this code; another 422 must not look like it.
	rec := post(other)
	var refused struct {
		Error string `json:"error"`
	}
	if rec.Code != http.StatusUnprocessableEntity || json.Unmarshal(rec.Body.Bytes(), &refused) != nil ||
		refused.Error != "upload_already_attached" || strings.Contains(rec.Body.String(), other) {
		t.Fatalf("other token %d %s", rec.Code, rec.Body.String())
	}
}
