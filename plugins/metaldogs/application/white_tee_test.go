package application_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/akarso/shopanda/plugins/metaldogs/application"
	"github.com/akarso/shopanda/plugins/metaldogs/domain"
	"github.com/akarso/shopanda/plugins/metaldogs/ports"
)

// listingTplStore lists every row as published (the design fake lists nothing).
type listingTplStore struct{ designTplStore }

func (m *listingTplStore) ListPublished(context.Context, string) ([]ports.PublishedTemplate, error) {
	out := make([]ports.PublishedTemplate, 0, len(m.rows))
	for _, r := range m.rows {
		out = append(out, ports.PublishedFromDomain(r))
	}
	return out, nil
}

// Until E7 nobody can buy a white tee, so the catalog hides it unless
// plugins.metaldogs.white_tee_enabled is on (local G6 checks). Every read path
// goes through the catalog: the template list, create/PATCH and generate.
func TestTemplateCatalog_HidesWhiteTeeUnlessEnabled(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	id := "aaaaaaaa-bbbb-4ccc-8ddd-000000000c08"
	store := &listingTplStore{designTplStore{rows: map[string]domain.Template{id: {
		ID: id, Slug: "t", Status: domain.TemplatePublished, Version: 1,
		PromptInstructions: domain.PromptInstructions{White: "W", Black: "B", PromptVersion: "c8-v1"},
	}}}}
	for _, tc := range []struct {
		white        bool
		want         []string
		wantDisabled []string
	}{
		{false, []string{domain.TeeBlack}, []string{domain.TeeWhite}},
		{true, []string{domain.TeeBlack, domain.TeeWhite}, nil},
	} {
		cat := &application.TemplateCatalog{Store: store, WhiteTee: tc.white}
		list, err := cat.ListPublished(ctx, "")
		if err != nil || len(list) != 1 || !reflect.DeepEqual(list[0].TeeColours, tc.want) ||
			!reflect.DeepEqual(list[0].TeeColoursDisabled, tc.wantDisabled) {
			t.Fatalf("white=%v list: %+v err=%v", tc.white, list, err)
		}
		pub, ok, err := cat.GetPublishedByID(ctx, id)
		if err != nil || !ok || !reflect.DeepEqual(pub.TeeColours, tc.want) {
			t.Fatalf("white=%v published: %v err=%v", tc.white, pub.TeeColours, err)
		}
		pin, ok, err := cat.GetPinnedByID(ctx, id)
		if err != nil || !ok || !reflect.DeepEqual(pin.TeeColours, tc.want) {
			t.Fatalf("white=%v pinned: %v err=%v", tc.white, pin.TeeColours, err)
		}
	}
}

// Setting off (the default): a template with a black-ink prompt still offers no
// white tee, so create refuses it and a white design saved earlier cannot generate,
// both as "disabled" so the refusal is told apart from a template that cannot.
func TestWhiteTeeOff_CreateAndGenerateRefuse(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, tplID, uploadID := bottomTitleDesignSvc(t, domain.TextPolicy{})
	withBlackPrompt(svc)
	svc.Templates.WhiteTee = false
	_, err := svc.Create(ctx, application.CreateInput{TemplateID: tplID, UploadID: uploadID, Texts: validTexts, TeeColour: tee("white")})
	assertDesignTeeErr(t, err, domain.TeeReasonDisabled)

	gen, _, designs, jobs, designID, token := teeGenFixture(t, domain.TeeWhite)
	gen.Templates.WhiteTee = false
	_, err = gen.RequestGenerate(ctx, designID, token, "k", "")
	assertGenerateTeeErr(t, err, domain.TeeReasonDisabled)
	d, _, _ := designs.GetByID(ctx, designID)
	if len(jobs.byID) != 0 || d.GenerationAttempts != 0 {
		t.Fatalf("no job, no attempt: jobs=%d design=%+v", len(jobs.byID), d)
	}
}

// Setting off and no black-ink prompt: the template cannot do white at all, so the
// reason stays "unavailable", not "disabled".
func TestWhiteTeeOff_TemplateWithoutBlackPromptStaysUnavailable(t *testing.T) {
	t.Parallel()
	svc, tplID, uploadID := bottomTitleDesignSvc(t, domain.TextPolicy{})
	svc.Templates.WhiteTee = false
	_, err := svc.Create(context.Background(), application.CreateInput{TemplateID: tplID, UploadID: uploadID, Texts: validTexts, TeeColour: tee("white")})
	assertDesignTeeErr(t, err, domain.TeeReasonUnavailable)
}
