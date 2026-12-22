package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/akarso/shopanda/plugins/metaldogs/application"
	"github.com/akarso/shopanda/plugins/metaldogs/domain"
	"github.com/akarso/shopanda/plugins/metaldogs/httpapi"
	"github.com/akarso/shopanda/plugins/metaldogs/ports"
)

type tplMem struct {
	rows map[string]domain.Template
	err  error
}

func (m *tplMem) InsertDraft(context.Context, domain.Template) error { return nil }
func (m *tplMem) LatestBySlug(context.Context, string) (domain.Template, bool, error) {
	return domain.Template{}, false, nil
}
func (m *tplMem) GetBySlugVersion(context.Context, string, int) (domain.Template, bool, error) {
	return domain.Template{}, false, nil
}
func (m *tplMem) LatestDraftBySlug(context.Context, string) (domain.Template, bool, error) {
	return domain.Template{}, false, nil
}
func (m *tplMem) DraftBySlugHash(context.Context, string, string) (domain.Template, bool, error) {
	return domain.Template{}, false, nil
}
func (m *tplMem) PublishedBySlug(context.Context, string) (domain.Template, bool, error) {
	return domain.Template{}, false, nil
}
func (m *tplMem) SetStatus(context.Context, string, string) error { return nil }
func (m *tplMem) PublishExclusive(context.Context, string, string) (domain.Template, error) {
	return domain.Template{}, nil
}
func (m *tplMem) RetireExclusive(context.Context, string) (domain.Template, error) {
	return domain.Template{}, nil
}

func (m *tplMem) ListPublished(_ context.Context, genre string) ([]ports.PublishedTemplate, error) {
	if m.err != nil {
		return nil, m.err
	}
	var out []ports.PublishedTemplate
	for _, r := range m.rows {
		if r.Status != domain.TemplatePublished {
			continue
		}
		if genre != "" && r.Genre != genre {
			continue
		}
		out = append(out, ports.PublishedFromDomain(r))
	}
	return out, nil
}

func (m *tplMem) GetPublishedByID(_ context.Context, id string) (ports.PublishedTemplate, bool, error) {
	if m.err != nil {
		return ports.PublishedTemplate{}, false, m.err
	}
	r, ok := m.rows[id]
	if !ok || r.Status != domain.TemplatePublished {
		return ports.PublishedTemplate{}, false, nil
	}
	return ports.PublishedFromDomain(r), true, nil
}

func (m *tplMem) GetPublicByID(_ context.Context, id string) (ports.PublishedTemplate, bool, error) {
	if m.err != nil {
		return ports.PublishedTemplate{}, false, m.err
	}
	r, ok := m.rows[id]
	if !ok {
		return ports.PublishedTemplate{}, false, nil
	}
	return ports.PublishedFromDomain(r), true, nil
}

func (m *tplMem) GetByID(_ context.Context, id string) (domain.Template, bool, error) {
	if m.err != nil {
		return domain.Template{}, false, m.err
	}
	r, ok := m.rows[id]
	if !ok {
		return domain.Template{}, false, nil
	}
	return r, true, nil
}

var _ ports.TemplateStore = (*tplMem)(nil)

func samplePublished(id, slug, genre string) domain.Template {
	now := time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)
	return domain.Template{
		ID: id, Slug: slug, Status: domain.TemplatePublished, Genre: genre,
		StyleCategory: "head_portrait", Version: 1, ContentHash: "h",
		PromptInstructions: domain.PromptInstructions{Text: "SECRET PROMPT", PromptVersion: "g2"},
		ModelParameters:    domain.ModelParameters{Model: "secret-model", Width: 1024, Height: 1024},
		PhotoRequirements:  domain.PhotoRequirements{Pose: "head_front"},
		TextFields: domain.TextFields{
			Editable: []domain.EditableText{{Key: "dog_name", MaxLength: 12, AllowedCharset: "latin_polish"}},
			Fixed:    []domain.FixedText{},
		},
		OutputConfig: domain.OutputConfig{
			CanvasWidth: 1024, CanvasHeight: 1024, Monochrome: true,
			PrintArea: domain.PrintArea{Width: 1024, Height: 1024},
		},
		ReferencePatternPath: "secret/ref.png",
		ThumbnailPath:        "secret/thumb.png",
		PublishedAt:          &now,
	}
}

func assertNoSecrets(t *testing.T, raw string) {
	t.Helper()
	for _, leak := range []string{
		"SECRET PROMPT", "secret-model", "content_hash", "prompt_instructions",
		"model_parameters", "reference_pattern", "thumbnail_path", "secret/ref", "secret/thumb",
	} {
		if strings.Contains(raw, leak) {
			t.Fatalf("DTO leaked %q: %s", leak, raw)
		}
	}
}

func TestListTemplates_DTOExcludesSecretsAndNonPublished(t *testing.T) {
	t.Parallel()
	pubID := "11111111-1111-4111-8111-111111111111"
	draftID := "22222222-2222-4222-8222-222222222222"
	retiredID := "33333333-3333-4333-8333-333333333333"
	store := &tplMem{rows: map[string]domain.Template{
		pubID: samplePublished(pubID, "head-front-blackmetal", "black_metal"),
		draftID: func() domain.Template {
			d := samplePublished(draftID, "drafty", "punk")
			d.Status = domain.TemplateDraft
			return d
		}(),
		retiredID: func() domain.Template {
			r := samplePublished(retiredID, "retired-slug", "punk")
			r.Status = domain.TemplateRetired
			return r
		}(),
	}}
	cat := &application.TemplateCatalog{Store: store}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/customizer/templates", nil)
	httpapi.ListTemplates(cat).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	raw := rec.Body.String()
	assertNoSecrets(t, raw)
	if strings.Contains(raw, "drafty") || strings.Contains(raw, "retired-slug") {
		t.Fatalf("non-published leaked: %s", raw)
	}
	var body struct {
		Templates []httpapi.PublicTemplate `json:"templates"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Templates) != 1 || body.Templates[0].ID != pubID || body.Templates[0].ThumbnailURL != nil {
		t.Fatalf("body = %+v", body)
	}
}

func TestListTemplates_GenreFilter(t *testing.T) {
	t.Parallel()
	a := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	b := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	store := &tplMem{rows: map[string]domain.Template{
		a: samplePublished(a, "a", "black_metal"),
		b: samplePublished(b, "b", "punk"),
	}}
	cat := &application.TemplateCatalog{Store: store}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/customizer/templates?genre=punk", nil)
	httpapi.ListTemplates(cat).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Templates []httpapi.PublicTemplate `json:"templates"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Templates) != 1 || body.Templates[0].Slug != "b" {
		t.Fatalf("body = %+v", body)
	}
}

func TestListTemplates_GenreCaseSensitiveEmpty(t *testing.T) {
	t.Parallel()
	id := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	store := &tplMem{rows: map[string]domain.Template{
		id: samplePublished(id, "a", "black_metal"),
	}}
	cat := &application.TemplateCatalog{Store: store}
	rec := httptest.NewRecorder()
	httpapi.ListTemplates(cat).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/customizer/templates?genre=Black_Metal", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Templates []httpapi.PublicTemplate `json:"templates"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Templates) != 0 {
		t.Fatalf("want empty list for mismatched casing, got %+v", body.Templates)
	}
}

func TestGetTemplate_HappyPathExcludesSecrets(t *testing.T) {
	t.Parallel()
	pubID := "11111111-1111-4111-8111-111111111111"
	store := &tplMem{rows: map[string]domain.Template{
		pubID: samplePublished(pubID, "pub", "punk"),
	}}
	cat := &application.TemplateCatalog{Store: store}
	mux := http.NewServeMux()
	mux.Handle("GET /api/customizer/templates/{id}", httpapi.GetTemplate(cat))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/customizer/templates/"+pubID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertNoSecrets(t, rec.Body.String())
	var dto httpapi.PublicTemplate
	if err := json.Unmarshal(rec.Body.Bytes(), &dto); err != nil {
		t.Fatal(err)
	}
	if dto.ID != pubID || dto.Slug != "pub" || dto.ThumbnailURL != nil {
		t.Fatalf("dto = %+v", dto)
	}
}

func TestGetTemplate_404ForDraftRetiredUnknownAndBadID(t *testing.T) {
	t.Parallel()
	pubID := "11111111-1111-4111-8111-111111111111"
	draftID := "22222222-2222-4222-8222-222222222222"
	retiredID := "33333333-3333-4333-8333-333333333333"
	store := &tplMem{rows: map[string]domain.Template{
		pubID: samplePublished(pubID, "pub", "punk"),
		draftID: func() domain.Template {
			d := samplePublished(draftID, "draft", "punk")
			d.Status = domain.TemplateDraft
			return d
		}(),
		retiredID: func() domain.Template {
			r := samplePublished(retiredID, "retired", "punk")
			r.Status = domain.TemplateRetired
			return r
		}(),
	}}
	cat := &application.TemplateCatalog{Store: store}
	mux := http.NewServeMux()
	mux.Handle("GET /api/customizer/templates/{id}", httpapi.GetTemplate(cat))

	cases := []struct {
		path string
		code int
	}{
		{"/api/customizer/templates/" + pubID, http.StatusOK},
		{"/api/customizer/templates/" + draftID, http.StatusNotFound},
		{"/api/customizer/templates/" + retiredID, http.StatusNotFound},
		{"/api/customizer/templates/00000000-0000-4000-8000-000000000099", http.StatusNotFound},
		{"/api/customizer/templates/not-a-uuid", http.StatusNotFound},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != tc.code {
			t.Fatalf("%s: status=%d want %d body=%s", tc.path, rec.Code, tc.code, rec.Body.String())
		}
		if tc.code == http.StatusNotFound {
			var errBody map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil || errBody["error"] != "not_found" {
				t.Fatalf("%s error json = %s", tc.path, rec.Body.String())
			}
		}
	}
}

func TestTemplates_NilCatalog_503(t *testing.T) {
	t.Parallel()
	assert503 := func(t *testing.T, cat *application.TemplateCatalog) {
		t.Helper()
		rec := httptest.NewRecorder()
		httpapi.ListTemplates(cat).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/customizer/templates", nil))
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("list status=%d", rec.Code)
		}
		var errBody map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil || errBody["error"] != "unavailable" {
			t.Fatalf("list body=%s", rec.Body.String())
		}
		mux := http.NewServeMux()
		mux.Handle("GET /api/customizer/templates/{id}", httpapi.GetTemplate(cat))
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/customizer/templates/11111111-1111-4111-8111-111111111111", nil))
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("get status=%d", rec.Code)
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil || errBody["error"] != "unavailable" {
			t.Fatalf("get body=%s", rec.Body.String())
		}
	}
	assert503(t, nil)
	assert503(t, &application.TemplateCatalog{}) // Store nil
}

func TestTemplates_StoreError_500(t *testing.T) {
	t.Parallel()
	store := &tplMem{err: errors.New("db down")}
	cat := &application.TemplateCatalog{Store: store}
	rec := httptest.NewRecorder()
	httpapi.ListTemplates(cat).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/customizer/templates", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("list status=%d", rec.Code)
	}
	var errBody map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil || errBody["error"] != "internal_error" {
		t.Fatalf("list body=%s", rec.Body.String())
	}

	mux := http.NewServeMux()
	mux.Handle("GET /api/customizer/templates/{id}", httpapi.GetTemplate(cat))
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/customizer/templates/11111111-1111-4111-8111-111111111111", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("get status=%d", rec.Code)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil || errBody["error"] != "internal_error" {
		t.Fatalf("get body=%s", rec.Body.String())
	}
}

func TestListTemplates_Title(t *testing.T) {
	t.Parallel()
	id := "22222222-2222-4222-8222-222222222222"
	row := samplePublished(id, "head-front-blackmetal", "black_metal")
	row.Title = map[string]string{"pl": "Portret z przodu", "en": "Front portrait"}
	cat := &application.TemplateCatalog{Store: &tplMem{rows: map[string]domain.Template{id: row}}}
	rec := httptest.NewRecorder()
	httpapi.ListTemplates(cat).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/customizer/templates", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"title":"Portret z przodu"`) {
		t.Fatalf("body = %s, want Polish title", rec.Body.String())
	}
}

func TestGetTemplate_TitleFallsBackToSlug(t *testing.T) {
	t.Parallel()
	id := "33333333-3333-4333-8333-333333333333"
	row := samplePublished(id, "old-row", "punk")
	row.Title = nil
	cat := &application.TemplateCatalog{Store: &tplMem{rows: map[string]domain.Template{id: row}}}
	mux := http.NewServeMux()
	mux.Handle("GET /api/customizer/templates/{id}", httpapi.GetTemplate(cat))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/customizer/templates/"+id, nil))
	var dto httpapi.PublicTemplate
	if err := json.Unmarshal(rec.Body.Bytes(), &dto); err != nil {
		t.Fatalf("status=%d body=%s err=%v", rec.Code, rec.Body.String(), err)
	}
	if dto.Title != "old-row" {
		t.Fatalf("Title = %q, want slug fallback", dto.Title)
	}
}

// The public DTO shows both design texts with role, options and allow_custom; never a prompt.
func TestListTemplates_ShowsBottomTitleOptions(t *testing.T) {
	t.Parallel()
	id := "11111111-1111-4111-8111-11111111b2b0"
	tpl := samplePublished(id, "head-front-blackmetal", "black_metal")
	tpl.PromptInstructions = domain.PromptInstructions{White: "SECRET WHITE", Black: "SECRET BLACK", PromptVersion: "g2b-v1"}
	tpl.TextFields.Editable = []domain.EditableText{
		{Key: "dog_name", Role: domain.RoleTopName, MaxLength: 12, AllowedCharset: "latin_polish"},
		{Key: "bottom_title", Role: domain.RoleBottomTitle, MaxLength: 30, AllowedCharset: "latin_polish",
			AllowCustom: true, Options: []string{"Kult Ciemnej Budy"}},
	}
	cat := &application.TemplateCatalog{Store: &tplMem{rows: map[string]domain.Template{id: tpl}}}
	rec := httptest.NewRecorder()
	httpapi.ListTemplates(cat).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/customizer/templates", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	raw := rec.Body.String()
	for _, want := range []string{
		`{"key":"dog_name","role":"top_name","max_length":12,"allowed_charset":"latin_polish","options":[],"allow_custom":false}`,
		`{"key":"bottom_title","role":"bottom_title","max_length":30,"allowed_charset":"latin_polish","options":["Kult Ciemnej Budy"],"allow_custom":true}`,
	} {
		if !strings.Contains(raw, want) {
			t.Fatalf("body lacks %s: %s", want, raw)
		}
	}
}

// white_tee_enabled defaults to off until E7: production lists only the black tee.
func TestListTemplates_TeeColoursFollowWhiteTeeSetting(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		whiteTee bool
		want     string
	}{
		{"default off", false, `"tee_colours":["black"]`},
		{"on", true, `"tee_colours":["black","white"]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			id := "11111111-1111-4111-8111-11111111c8c9"
			tpl := samplePublished(id, "head-front-blackmetal", "black_metal")
			tpl.PromptInstructions = domain.PromptInstructions{White: "SECRET WHITE", Black: "SECRET BLACK", PromptVersion: "c8-v1"}
			cat := &application.TemplateCatalog{Store: &tplMem{rows: map[string]domain.Template{id: tpl}}, WhiteTee: tc.whiteTee}
			rec := httptest.NewRecorder()
			httpapi.ListTemplates(cat).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/customizer/templates", nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
			}
			raw := rec.Body.String()
			if !strings.Contains(raw, tc.want) {
				t.Fatalf("body lacks %s: %s", tc.want, raw)
			}
			for _, leak := range []string{"SECRET WHITE", "SECRET BLACK"} {
				if strings.Contains(raw, leak) {
					t.Fatalf("DTO leaked %q: %s", leak, raw)
				}
			}
		})
	}
}

// A template published before G2b has no black prompt: only the black tee.
func TestListTemplates_LegacyOffersBlackTeeOnly(t *testing.T) {
	t.Parallel()
	id := "11111111-1111-4111-8111-11111111c8c8"
	cat := &application.TemplateCatalog{Store: &tplMem{rows: map[string]domain.Template{id: samplePublished(id, "legacy", "black_metal")}}, WhiteTee: true}
	rec := httptest.NewRecorder()
	httpapi.ListTemplates(cat).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/customizer/templates", nil))
	if !strings.Contains(rec.Body.String(), `"tee_colours":["black"]`) {
		t.Fatalf("body = %s", rec.Body.String())
	}
}
