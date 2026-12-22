package application_test

import (
	"context"
	"errors"
	"testing"

	"github.com/akarso/shopanda/plugins/metaldogs/application"
	"github.com/akarso/shopanda/plugins/metaldogs/domain"
)

func tee(s string) *string { return &s }

func assertDesignTeeErr(t *testing.T, err error, reason string) {
	t.Helper()
	var de *application.DesignError
	if err == nil || !errors.As(err, &de) || de.Code != application.DesignErrInvalidTeeColour || de.Reason != reason {
		t.Fatalf("err = %#v, want invalid_tee_colour/%s", err, reason)
	}
}

func assertGenerateTeeErr(t *testing.T, err error, reason string) {
	t.Helper()
	var ge *application.GenerateError
	if err == nil || !errors.As(err, &ge) || ge.Code != application.GenerateErrInvalidTeeColour || ge.Reason != reason {
		t.Fatalf("err = %#v, want invalid_tee_colour/%s", err, reason)
	}
}

// withBlackPrompt gives every template row in the design fixture a black-ink prompt.
// withBlackPrompt gives the template a black-ink prompt and turns the white tee on
// (plugins.metaldogs.white_tee_enabled), as for a local G6 check.
func withBlackPrompt(svc *application.DesignService) {
	svc.Templates.WhiteTee = true
	store := svc.Templates.Store.(*designTplStore)
	for id, row := range store.rows {
		row.PromptInstructions = domain.PromptInstructions{White: "W", Black: "B", PromptVersion: "c8-v1"}
		store.rows[id] = row
	}
}

var validTexts = map[string]string{"dog_name": "Burek", "bottom_title": "Kult Ciemnej Budy"}

func TestDesignService_TeeColour_Create(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, tplID, uploadID := bottomTitleDesignSvc(t, domain.TextPolicy{})
	// The fixture template has no black prompt: only a black tee.
	_, err := svc.Create(ctx, application.CreateInput{TemplateID: tplID, UploadID: uploadID, Texts: validTexts, TeeColour: tee("white")})
	assertDesignTeeErr(t, err, domain.TeeReasonUnavailable)
	_, err = svc.Create(ctx, application.CreateInput{TemplateID: tplID, UploadID: uploadID, Texts: validTexts, TeeColour: tee("red")})
	assertDesignTeeErr(t, err, domain.TeeReasonUnknown)
	_, err = svc.Create(ctx, application.CreateInput{TemplateID: tplID, UploadID: uploadID, Texts: validTexts, TeeColour: tee("")})
	assertDesignTeeErr(t, err, domain.TeeReasonMissing)

	withBlackPrompt(svc)
	created, err := svc.Create(ctx, application.CreateInput{TemplateID: tplID, UploadID: uploadID, Texts: validTexts, TeeColour: tee("white")})
	if err != nil || created.TeeColour != domain.TeeWhite {
		t.Fatalf("created %+v err=%v", created, err)
	}
}

func TestDesignService_TeeColour_CreateWithoutIsUnset(t *testing.T) {
	t.Parallel()
	svc, tplID, uploadID := bottomTitleDesignSvc(t, domain.TextPolicy{})
	created, err := svc.Create(context.Background(), application.CreateInput{TemplateID: tplID, UploadID: uploadID, Texts: validTexts})
	if err != nil || created.TeeColour != "" {
		t.Fatalf("created %+v err=%v", created, err)
	}
}

func TestDesignService_TeeColour_Patch(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, tplID, uploadID := bottomTitleDesignSvc(t, domain.TextPolicy{})
	created, err := svc.Create(ctx, application.CreateInput{TemplateID: tplID, UploadID: uploadID, Texts: validTexts, TeeColour: tee("black")})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.Patch(ctx, created.ID, created.OwnerToken, application.PatchInput{TeeColour: tee("white")})
	assertDesignTeeErr(t, err, domain.TeeReasonUnavailable)

	withBlackPrompt(svc)
	repo := svc.Designs.(*bindingDesignRepo).designs
	d, _, _ := repo.GetByID(ctx, created.ID)
	d.Status = domain.DesignPreviewReady
	_ = repo.Insert(ctx, d)
	got, err := svc.Patch(ctx, created.ID, created.OwnerToken, application.PatchInput{TeeColour: tee("white")})
	if err != nil || got.TeeColour != domain.TeeWhite || got.Status != domain.DesignDraft {
		t.Fatalf("patch %+v err=%v", got, err)
	}
	stored, _, _ := repo.GetByID(ctx, created.ID)
	if stored.TeeColour != domain.TeeWhite {
		t.Fatalf("stored tee = %q", stored.TeeColour)
	}

	d.Status = domain.DesignApproved
	d.TeeColour = domain.TeeWhite
	_ = repo.Insert(ctx, d)
	_, err = svc.Patch(ctx, created.ID, created.OwnerToken, application.PatchInput{TeeColour: tee("black")})
	var de *application.DesignError
	if err == nil || !errors.As(err, &de) || de.Code != application.DesignErrInvalidTransition {
		t.Fatalf("approved patch err = %v", err)
	}
}

// teeGenFixture is genFixture with the G2b texts and both prompts, and the design's tee.
func teeGenFixture(t *testing.T, teeColour string) (*application.GenerateService, *application.GenerateWorker, *designMemRepo, *genJobRepo, string, string) {
	t.Helper()
	svc, worker, designs, jobs, _, _, _, _, designID, token, _ := genFixture(t)
	useG2bTexts(t, svc, designs, designID, validTexts)
	svc.Templates.WhiteTee = true
	store := svc.Templates.Store.(*designTplStore)
	for id, row := range store.rows {
		row.PromptInstructions = domain.PromptInstructions{White: "W", Black: "B", PromptVersion: "c8-v1"}
		store.rows[id] = row
	}
	setTee(designs, designID, teeColour)
	return svc, worker, designs, jobs, designID, token
}

func setTee(designs *designMemRepo, designID, teeColour string) {
	designs.mu.Lock()
	d := designs.byID[designID]
	d.TeeColour = teeColour
	designs.byID[designID] = d
	designs.mu.Unlock()
}

func TestGenerate_TeeColourMissingBeforeLimit(t *testing.T) {
	t.Parallel()
	svc, _, designs, jobs, designID, token := teeGenFixture(t, "")
	designs.mu.Lock()
	d := designs.byID[designID]
	d.GenerationAttempts = 3
	designs.byID[designID] = d
	designs.mu.Unlock()
	_, err := svc.RequestGenerate(context.Background(), designID, token, "k", "")
	assertGenerateTeeErr(t, err, domain.TeeReasonMissing)
	if len(jobs.byID) != 0 {
		t.Fatal("no job for a design without a tee colour")
	}
}

func TestGenerate_TeeColourUnavailable(t *testing.T) {
	t.Parallel()
	svc, _, designs, _, designID, token := teeGenFixture(t, domain.TeeWhite)
	store := svc.Templates.Store.(*designTplStore)
	for id, row := range store.rows {
		row.PromptInstructions = domain.PromptInstructions{Text: "old", PromptVersion: "v1"}
		store.rows[id] = row
	}
	_, err := svc.RequestGenerate(context.Background(), designID, token, "k", "")
	assertGenerateTeeErr(t, err, domain.TeeReasonUnavailable)
	_ = designs
}

func TestGenerate_JobRecordsInk(t *testing.T) {
	t.Parallel()
	svc, _, _, jobs, designID, token := teeGenFixture(t, domain.TeeWhite)
	view, err := svc.RequestGenerate(context.Background(), designID, token, "k", "")
	if err != nil {
		t.Fatal(err)
	}
	if j := jobs.byID[view.ID]; j.Ink != domain.InkBlack {
		t.Fatalf("job ink = %q, want black (white tee)", j.Ink)
	}
}

func TestGenerate_ReplayAfterTeeChangeConflicts(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, _, designs, jobs, designID, token := teeGenFixture(t, domain.TeeBlack)
	first, err := svc.RequestGenerate(ctx, designID, token, "k", "")
	if err != nil {
		t.Fatal(err)
	}
	setTee(designs, designID, domain.TeeWhite)
	_, err = svc.RequestGenerate(ctx, designID, token, "k", "")
	var ge *application.GenerateError
	if err == nil || !errors.As(err, &ge) || ge.Code != application.GenerateErrConflict || ge.JobID != first.ID {
		t.Fatalf("replay after tee change: %v", err)
	}
	_ = jobs
}

// A job written before C8 has no ink: it replays for a black-tee design, not a white one.
func TestGenerate_PreC8JobReplaysForBlackTee(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, _, designs, jobs, designID, token := teeGenFixture(t, domain.TeeBlack)
	first, err := svc.RequestGenerate(ctx, designID, token, "k", "")
	if err != nil {
		t.Fatal(err)
	}
	jobs.mu.Lock()
	j := jobs.byID[first.ID]
	j.Ink = ""
	jobs.byID[first.ID] = j
	jobs.mu.Unlock()
	if again, err := svc.RequestGenerate(ctx, designID, token, "k", ""); err != nil || again.ID != first.ID {
		t.Fatalf("pre-C8 replay black: %+v %v", again, err)
	}
	setTee(designs, designID, domain.TeeWhite)
	var ge *application.GenerateError
	if _, err := svc.RequestGenerate(ctx, designID, token, "k", ""); err == nil || !errors.As(err, &ge) || ge.Code != application.GenerateErrConflict {
		t.Fatalf("pre-C8 replay white: %v", err)
	}
}

// Insert race: another request with the same key wins between lookup and insert, with
// the other ink. The second call site must compare ink too.
func TestGenerate_InsertRaceComparesInk(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, _, designs, jobs, designID, token := teeGenFixture(t, domain.TeeWhite)
	d, _, _ := designs.GetByID(ctx, designID)
	jobs.raceInsert = func() {
		other := domain.NewQueuedJob("race-job", designID, "k", "fake", 1, d.UpdatedAt, "", d.SourceAssetID, d.TemplateVersion,
			domain.TextsDigestFor(d.Texts), domain.InkWhite)
		other.Status = domain.JobSucceeded
		_ = jobs.insertLocked(other)
	}
	_, err := svc.RequestGenerate(ctx, designID, token, "k", "")
	var ge *application.GenerateError
	if err == nil || !errors.As(err, &ge) || ge.Code != application.GenerateErrConflict || ge.JobID != "race-job" {
		t.Fatalf("insert race with other ink: %v", err)
	}
}

// The worker draws with the ink the job recorded, not the design's tee as it reads
// later: a tee changed behind the guard cannot switch the prompt (C8 review).
func TestGenerateWorker_UsesJobInkNotDesignTee(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, worker, designs, _, designID, token := teeGenFixture(t, domain.TeeBlack)
	prov := worker.Provider.(*countingProvider)
	view, err := svc.RequestGenerate(ctx, designID, token, "k", "")
	if err != nil {
		t.Fatal(err)
	}
	setTee(designs, designID, domain.TeeWhite) // would mean black ink, prompt "B"
	if err := worker.Process(ctx, view.ID, designID, 1); err != nil {
		t.Fatal(err)
	}
	prov.mu.Lock()
	defer prov.mu.Unlock()
	if prov.calls != 1 || prov.lastPrompt != "W" {
		t.Fatalf("calls=%d prompt=%q, want the job's white-ink prompt W", prov.calls, prov.lastPrompt)
	}
}

// A PATCH of the tee colour that lands between generate's read and BeginGenerating
// is refused as a conflict (409), so no job pairs one tee with the other ink.
func TestGenerate_TeeChangedDuringBeginIsConflict(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, _, designs, jobs, designID, token := teeGenFixture(t, domain.TeeBlack)
	jobs.raceInsert = func() { setTee(designs, designID, domain.TeeWhite) }
	_, err := svc.RequestGenerate(ctx, designID, token, "k", "")
	var ge *application.GenerateError
	if err == nil || !errors.As(err, &ge) || ge.Code != application.GenerateErrConflict {
		t.Fatalf("err = %#v, want conflict", err)
	}
	d, _, _ := designs.GetByID(ctx, designID)
	if d.Status != domain.DesignDraft || d.GenerationAttempts != 0 || d.TeeColour != domain.TeeWhite {
		t.Fatalf("design after refused begin: %+v", d)
	}
}
