package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/akarso/shopanda/plugins/metaldogs/application"
	"github.com/akarso/shopanda/plugins/metaldogs/domain"
	"github.com/akarso/shopanda/plugins/metaldogs/httpapi"
	"github.com/akarso/shopanda/plugins/metaldogs/ports"
	"github.com/akarso/shopanda/plugins/metaldogs/testutil"
)

// Reuse lightweight fakes from designs_test via duplicated minimal wiring.

type gJobRepo struct {
	job   domain.GenerationJob
	byID  map[string]domain.GenerationJob
	nJobs int
}

func (g *gJobRepo) Insert(context.Context, domain.GenerationJob) error { return nil }
func (g *gJobRepo) GetByID(_ context.Context, id string) (domain.GenerationJob, bool, error) {
	if g.byID != nil {
		j, ok := g.byID[id]
		return j, ok, nil
	}
	if g.job.ID == id {
		return g.job, true, nil
	}
	return domain.GenerationJob{}, false, nil
}
func (g *gJobRepo) GetByIdempotency(_ context.Context, designID, key string) (domain.GenerationJob, bool, error) {
	if g.job.DesignID == designID && g.job.IdempotencyKey == key {
		return g.job, true, nil
	}
	return domain.GenerationJob{}, false, nil
}
func (g *gJobRepo) GetActiveByDesign(context.Context, string) (domain.GenerationJob, bool, error) {
	return domain.GenerationJob{}, false, nil
}
func (g *gJobRepo) BeginGenerating(_ context.Context, j domain.GenerationJob, _ domain.Design, _ time.Time, _ int, _ string) error {
	g.job = j
	g.nJobs++
	if g.byID != nil {
		g.byID[j.ID] = j
	}
	return nil
}
func (g *gJobRepo) ClaimForWork(_ context.Context, id string, lease time.Duration) (domain.GenerationJob, error) {
	if g.job.ID != id {
		return domain.GenerationJob{}, ports.ErrGenerationJobStale
	}
	j := g.job
	if err := j.ClaimForWork(time.Now().UTC(), lease); err != nil {
		return domain.GenerationJob{}, ports.ErrGenerationJobStale
	}
	g.job = j
	return j, nil
}
func (g *gJobRepo) ClaimLeaseExpired(context.Context, string, time.Duration) (bool, error) {
	return false, nil
}
func (g *gJobRepo) InvalidateClaim(context.Context, string) error { return nil }
func (g *gJobRepo) Update(_ context.Context, j domain.GenerationJob, _ string) error {
	g.job = j
	return nil
}
func (g *gJobRepo) PersistArtwork(context.Context, domain.GenerationJob, domain.Asset) ([]ports.DeletedBlobRef, error) {
	return nil, nil
}
func (g *gJobRepo) CompleteSuccess(context.Context, domain.GenerationJob, domain.Asset, domain.Design) ([]ports.DeletedBlobRef, error) {
	return nil, nil
}
func (g *gJobRepo) FinalizeSuccess(context.Context, domain.GenerationJob, domain.Design, domain.Asset) ([]ports.DeletedBlobRef, error) {
	return nil, nil
}
func (g *gJobRepo) CompleteFailure(context.Context, domain.GenerationJob, domain.Design) error {
	return nil
}
func (g *gJobRepo) FailActive(context.Context, string, string, string, string, int64, time.Time) error {
	return nil
}

var _ ports.GenerationJobRepository = (*gJobRepo)(nil)

func TestGenerateDesign_HTTP(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	designID := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	jobID := "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	uploadID := "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	token, hash, err := application.MintOwnerToken()
	if err != nil {
		t.Fatal(err)
	}
	designs := &dDesignRepo{byID: map[string]domain.Design{
		designID: {
			ID: designID, Status: domain.DesignDraft, SourceAssetID: uploadID,
			OwnerTokenHash: hash, Texts: map[string]string{"dog_name": "Burek"},
			ExpiresAt: now.Add(time.Hour), UpdatedAt: now, CreatedAt: now,
			TemplateID: "t1", TemplateVersion: 1, TeeColour: domain.TeeBlack,
		},
	}}
	jobs := &gJobRepo{}
	ids := &testutil.FixedGenerator{ID: jobID}
	svc := &application.GenerateService{
		Designs: designs, Jobs: jobs, Assets: &dAssetRepo{byID: map[string]domain.Asset{
			uploadID: {
				ID: uploadID, Type: domain.AssetTypeSource,
				StorageKey: "private/blobs/metaldogs/source/2026/11/" + uploadID + ".jpg",
				MimeType:   "image/jpeg", SizeBytes: 10, Width: 64, Height: 64, Checksum: "sha256:x",
				DeleteAfter: now.Add(time.Hour), OwnerRef: designID,
			},
		}},
		IDs: ids, Clock: testutil.NewFakeClock(now),
		Enqueue:   func(context.Context, string, string) error { return nil },
		Templates: genTemplates(), Provider: "fake", MaxAttempts: 3,
	}
	mux := http.NewServeMux()
	mux.Handle("POST /api/customizer/designs/{id}/generate", httpapi.GenerateDesign(svc))
	mux.Handle("GET /api/customizer/generation-jobs/{id}", httpapi.GetGenerationJob(svc))

	req := httptest.NewRequest(http.MethodPost, "/api/customizer/designs/"+designID+"/generate", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Idempotency-Key", "idem-http-1")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body httpapi.GenerateAccepted
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.JobID == "" || body.Status != domain.JobQueued || body.RetryAfter != 2 {
		t.Fatalf("%+v", body)
	}

	// Idempotent replay
	req2 := httptest.NewRequest(http.MethodPost, "/api/customizer/designs/"+designID+"/generate", nil)
	req2.Header.Set("Authorization", "Bearer "+token)
	req2.Header.Set("Idempotency-Key", "idem-http-1")
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusAccepted {
		t.Fatalf("replay status=%d", rec2.Code)
	}

	get := httptest.NewRequest(http.MethodGet, "/api/customizer/generation-jobs/"+body.JobID, nil)
	get.Header.Set("Authorization", "Bearer "+token)
	grec := httptest.NewRecorder()
	mux.ServeHTTP(grec, get)
	if grec.Code != http.StatusOK {
		t.Fatalf("get status=%d body=%s", grec.Code, grec.Body.String())
	}

	// Missing idempotency
	req3 := httptest.NewRequest(http.MethodPost, "/api/customizer/designs/"+designID+"/generate", nil)
	req3.Header.Set("Authorization", "Bearer "+token)
	rec3 := httptest.NewRecorder()
	mux.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusBadRequest || !strings.Contains(rec3.Body.String(), application.GenerateErrBadRequest) {
		t.Fatalf("missing key: %d %s", rec3.Code, rec3.Body.String())
	}
}

func TestGenerateDesign_NilService(t *testing.T) {
	t.Parallel()
	h := httpapi.GenerateDesign(nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d", rec.Code)
	}
}

func TestGenerateDesign_LimitReached(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	designID := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	uploadID := "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	jobID := "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	token, hash, err := application.MintOwnerToken()
	if err != nil {
		t.Fatal(err)
	}
	finished := now.Add(-time.Second)
	jobs := &gJobRepo{byID: map[string]domain.GenerationJob{
		jobID: {
			ID: jobID, DesignID: designID, Status: domain.JobSucceeded, Attempt: 3,
			QueuedAt: now.Add(-time.Minute), FinishedAt: &finished,
		},
	}}
	svc := &application.GenerateService{
		Designs: &dDesignRepo{byID: map[string]domain.Design{
			designID: {
				ID: designID, Status: domain.DesignPreviewReady, SourceAssetID: uploadID,
				OwnerTokenHash: hash, Texts: map[string]string{"dog_name": "Burek"},
				ExpiresAt: now.Add(time.Hour), UpdatedAt: now, CreatedAt: now,
				TemplateID: "t1", TemplateVersion: 1, GenerationAttempts: 3, LatestJobID: jobID, TeeColour: domain.TeeBlack,
			},
		}},
		Jobs: jobs,
		Assets: &dAssetRepo{byID: map[string]domain.Asset{
			uploadID: {
				ID: uploadID, Type: domain.AssetTypeSource,
				StorageKey: "private/blobs/metaldogs/source/2026/11/" + uploadID + ".jpg",
				MimeType:   "image/jpeg", SizeBytes: 10, Width: 64, Height: 64, Checksum: "sha256:x",
				DeleteAfter: now.Add(time.Hour), OwnerRef: designID,
			},
		}},
		IDs: &testutil.FixedGenerator{ID: "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee"}, Clock: testutil.NewFakeClock(now),
		Enqueue:   func(context.Context, string, string) error { return nil },
		Templates: genTemplates(), Provider: "fake", MaxAttempts: 3, Cooldown: domain.DefaultGenerationCooldown,
	}
	mux := http.NewServeMux()
	mux.Handle("POST /api/customizer/designs/{id}/generate", httpapi.GenerateDesign(svc))
	req := httptest.NewRequest(http.MethodPost, "/api/customizer/designs/"+designID+"/generate", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Idempotency-Key", "idem-limit")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["error"] != application.GenerateErrLimitReached {
		t.Fatalf("body=%v", body)
	}
	if _, ok := body["retry_after"]; ok {
		t.Fatalf("limit_reached must omit retry_after: %v", body)
	}
	if rec.Header().Get("Retry-After") != "" {
		t.Fatalf("limit_reached must omit Retry-After header, got %q", rec.Header().Get("Retry-After"))
	}
	if jobs.nJobs != 0 || len(jobs.byID) != 1 {
		t.Fatalf("no new job: nJobs=%d len=%d", jobs.nJobs, len(jobs.byID))
	}
}

func TestGenerateDesign_Cooldown(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	designID := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	uploadID := "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	jobID := "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	token, hash, err := application.MintOwnerToken()
	if err != nil {
		t.Fatal(err)
	}
	finished := now.Add(-5 * time.Second)
	jobs := &gJobRepo{byID: map[string]domain.GenerationJob{
		jobID: {
			ID: jobID, DesignID: designID, Status: domain.JobSucceeded, Attempt: 1,
			QueuedAt: now.Add(-time.Minute), FinishedAt: &finished,
		},
	}}
	svc := &application.GenerateService{
		Designs: &dDesignRepo{byID: map[string]domain.Design{
			designID: {
				ID: designID, Status: domain.DesignPreviewReady, SourceAssetID: uploadID,
				OwnerTokenHash: hash, Texts: map[string]string{"dog_name": "Burek"},
				ExpiresAt: now.Add(time.Hour), UpdatedAt: now, CreatedAt: now,
				TemplateID: "t1", TemplateVersion: 1, GenerationAttempts: 1, LatestJobID: jobID, TeeColour: domain.TeeBlack,
			},
		}},
		Jobs: jobs,
		Assets: &dAssetRepo{byID: map[string]domain.Asset{
			uploadID: {
				ID: uploadID, Type: domain.AssetTypeSource,
				StorageKey: "private/blobs/metaldogs/source/2026/11/" + uploadID + ".jpg",
				MimeType:   "image/jpeg", SizeBytes: 10, Width: 64, Height: 64, Checksum: "sha256:x",
				DeleteAfter: now.Add(time.Hour), OwnerRef: designID,
			},
		}},
		IDs: &testutil.FixedGenerator{ID: "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee"}, Clock: testutil.NewFakeClock(now),
		Enqueue:   func(context.Context, string, string) error { return nil },
		Templates: genTemplates(), Provider: "fake", MaxAttempts: 3, Cooldown: 30 * time.Second,
	}
	mux := http.NewServeMux()
	mux.Handle("POST /api/customizer/designs/{id}/generate", httpapi.GenerateDesign(svc))
	req := httptest.NewRequest(http.MethodPost, "/api/customizer/designs/"+designID+"/generate", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Idempotency-Key", "idem-cd")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Retry-After"); got != "25" {
		t.Fatalf("Retry-After=%q want 25", got)
	}
	var body map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["error"] != application.GenerateErrCooldown {
		t.Fatalf("body=%v", body)
	}
	if int(body["retry_after"].(float64)) != 25 {
		t.Fatalf("retry_after=%v", body["retry_after"])
	}
	if body["job_id"] != jobID {
		t.Fatalf("cooldown body missing job_id: %v", body)
	}
	if jobs.nJobs != 0 || len(jobs.byID) != 1 {
		t.Fatalf("no new job: nJobs=%d len=%d", jobs.nJobs, len(jobs.byID))
	}
}

func TestGenerateDesign_InFlightCooldownIncludesJobID(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	designID := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbb01"
	uploadID := "dddddddd-dddd-4ddd-8ddd-dddddddddd01"
	jobID := "cccccccc-cccc-4ccc-8ccc-cccccccccc01"
	token, hash, err := application.MintOwnerToken()
	if err != nil {
		t.Fatal(err)
	}
	jobs := &gJobRepo{byID: map[string]domain.GenerationJob{
		jobID: {
			ID: jobID, DesignID: designID, Status: domain.JobRunning, Attempt: 1,
			QueuedAt: now.Add(-time.Second),
		},
	}}
	svc := &application.GenerateService{
		Designs: &dDesignRepo{byID: map[string]domain.Design{
			designID: {
				ID: designID, Status: domain.DesignPreviewReady, SourceAssetID: uploadID,
				OwnerTokenHash: hash, Texts: map[string]string{"dog_name": "Burek"},
				ExpiresAt: now.Add(time.Hour), UpdatedAt: now, CreatedAt: now,
				TemplateID: "t1", TemplateVersion: 1, GenerationAttempts: 1, LatestJobID: jobID, TeeColour: domain.TeeBlack,
			},
		}},
		Jobs: jobs,
		Assets: &dAssetRepo{byID: map[string]domain.Asset{
			uploadID: {
				ID: uploadID, Type: domain.AssetTypeSource,
				StorageKey: "private/blobs/metaldogs/source/2026/11/" + uploadID + ".jpg",
				MimeType:   "image/jpeg", SizeBytes: 10, Width: 64, Height: 64, Checksum: "sha256:x",
				DeleteAfter: now.Add(time.Hour), OwnerRef: designID,
			},
		}},
		IDs: &testutil.FixedGenerator{ID: "eeeeeeee-eeee-4eee-8eee-eeeeeeeeee01"}, Clock: testutil.NewFakeClock(now),
		Enqueue:   func(context.Context, string, string) error { return nil },
		Templates: genTemplates(), Provider: "fake", MaxAttempts: 3, Cooldown: 30 * time.Second,
	}
	mux := http.NewServeMux()
	mux.Handle("POST /api/customizer/designs/{id}/generate", httpapi.GenerateDesign(svc))
	req := httptest.NewRequest(http.MethodPost, "/api/customizer/designs/"+designID+"/generate", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Idempotency-Key", "idem-inflight")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Retry-After"); got != "30" {
		t.Fatalf("Retry-After=%q want 30", got)
	}
	var body map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["error"] != application.GenerateErrCooldown || body["job_id"] != jobID {
		t.Fatalf("inflight cooldown body=%v", body)
	}
	if int(body["retry_after"].(float64)) != 30 {
		t.Fatalf("retry_after=%v", body["retry_after"])
	}
}

func TestGenerateDesign_EnqueueUnavailableIncludesJobID(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	designID := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	jobID := "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	uploadID := "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	token, hash, err := application.MintOwnerToken()
	if err != nil {
		t.Fatal(err)
	}
	svc := &application.GenerateService{
		Designs: &dDesignRepo{byID: map[string]domain.Design{
			designID: {
				ID: designID, Status: domain.DesignDraft, SourceAssetID: uploadID,
				OwnerTokenHash: hash, Texts: map[string]string{"dog_name": "Burek"},
				ExpiresAt: now.Add(time.Hour), UpdatedAt: now, CreatedAt: now,
				TemplateID: "t1", TemplateVersion: 1, TeeColour: domain.TeeBlack,
			},
		}},
		Jobs: &gJobRepo{},
		Assets: &dAssetRepo{byID: map[string]domain.Asset{
			uploadID: {
				ID: uploadID, Type: domain.AssetTypeSource,
				StorageKey: "private/blobs/metaldogs/source/2026/11/" + uploadID + ".jpg",
				MimeType:   "image/jpeg", SizeBytes: 10, Width: 64, Height: 64, Checksum: "sha256:x",
				DeleteAfter: now.Add(time.Hour), OwnerRef: designID,
			},
		}},
		IDs: &testutil.FixedGenerator{ID: jobID}, Clock: testutil.NewFakeClock(now),
		Enqueue:   func(context.Context, string, string) error { return context.DeadlineExceeded },
		Templates: genTemplates(), Provider: "fake", MaxAttempts: 3,
	}
	mux := http.NewServeMux()
	mux.Handle("POST /api/customizer/designs/{id}/generate", httpapi.GenerateDesign(svc))
	req := httptest.NewRequest(http.MethodPost, "/api/customizer/designs/"+designID+"/generate", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Idempotency-Key", "idem-503")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["error"] != application.GenerateErrUnavailable || body["job_id"] != jobID {
		t.Fatalf("%+v", body)
	}
}

// genTemplates is the pinned template "t1" the generate fixtures' designs point at.
func genTemplates() *application.TemplateCatalog {
	return &application.TemplateCatalog{Store: &tplMem{rows: map[string]domain.Template{
		"t1": samplePublished("t1", "t1", "black_metal"),
	}}}
}

func TestGenerateDesign_InvalidTextsBody(t *testing.T) {
	t.Parallel()
	tpl := samplePublished("t1", "t1", "black_metal")
	tpl.TextFields.Editable = []domain.EditableText{
		{Key: "dog_name", Role: domain.RoleTopName, MaxLength: 12, AllowedCharset: "latin_polish"},
		{Key: "bottom_title", Role: domain.RoleBottomTitle, MaxLength: 30, AllowedCharset: "latin_polish", AllowCustom: true},
	}
	rec := postGenerateWithTemplates(t, map[string]domain.Template{"t1": tpl}, domain.TeeBlack)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"error":"invalid_texts","field":"bottom_title","reason":"missing"}` {
		t.Fatalf("body = %s", got)
	}
}

// Same status as design create when the pinned template row is gone.
func TestGenerateDesign_PinnedTemplateMissingIs422(t *testing.T) {
	t.Parallel()
	rec := postGenerateWithTemplates(t, map[string]domain.Template{}, domain.TeeBlack)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"error":"template_unavailable"}` {
		t.Fatalf("body = %s", got)
	}
}

// Generate checks the tee colour before the texts (C8).
func TestGenerateDesign_InvalidTeeColourBody(t *testing.T) {
	t.Parallel()
	rec := postGenerateWithTemplates(t, map[string]domain.Template{"t1": samplePublished("t1", "t1", "black_metal")}, "")
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"error":"invalid_tee_colour","reason":"missing"}` {
		t.Fatalf("body = %s", got)
	}
}

// postGenerateWithTemplates serves one owned draft pinned to template "t1" v1, with tee.
func postGenerateWithTemplates(t *testing.T, rows map[string]domain.Template, tee string) *httptest.ResponseRecorder {
	t.Helper()
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	designID := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb2"
	uploadID := "dddddddd-dddd-4ddd-8ddd-ddddddddddd2"
	token, hash, err := application.MintOwnerToken()
	if err != nil {
		t.Fatal(err)
	}
	svc := &application.GenerateService{
		Designs: &dDesignRepo{byID: map[string]domain.Design{
			designID: {
				ID: designID, Status: domain.DesignDraft, SourceAssetID: uploadID,
				OwnerTokenHash: hash, Texts: map[string]string{"dog_name": "Burek"},
				ExpiresAt: now.Add(time.Hour), UpdatedAt: now, CreatedAt: now,
				TemplateID: "t1", TemplateVersion: 1, TeeColour: tee,
			},
		}},
		Jobs: &gJobRepo{},
		Assets: &dAssetRepo{byID: map[string]domain.Asset{
			uploadID: {
				ID: uploadID, Type: domain.AssetTypeSource,
				StorageKey: "private/blobs/metaldogs/source/2026/11/" + uploadID + ".jpg",
				MimeType:   "image/jpeg", SizeBytes: 10, Width: 64, Height: 64, Checksum: "sha256:x",
				DeleteAfter: now.Add(time.Hour), OwnerRef: designID,
			},
		}},
		IDs: &testutil.FixedGenerator{ID: "cccccccc-cccc-4ccc-8ccc-ccccccccccc2"}, Clock: testutil.NewFakeClock(now),
		Enqueue:   func(context.Context, string, string) error { return nil },
		Templates: &application.TemplateCatalog{Store: &tplMem{rows: rows}},
		Provider:  "fake", MaxAttempts: 3,
	}
	mux := http.NewServeMux()
	mux.Handle("POST /api/customizer/designs/{id}/generate", httpapi.GenerateDesign(svc))
	req := httptest.NewRequest(http.MethodPost, "/api/customizer/designs/"+designID+"/generate", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Idempotency-Key", "idem-texts")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}
