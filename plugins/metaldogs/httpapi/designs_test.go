package httpapi_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/akarso/shopanda/internal/domain/identity"
	"github.com/akarso/shopanda/internal/interfaces/http/storefront"
	platformauth "github.com/akarso/shopanda/internal/platform/auth"
	"github.com/akarso/shopanda/plugins/metaldogs/application"
	"github.com/akarso/shopanda/plugins/metaldogs/domain"
	"github.com/akarso/shopanda/plugins/metaldogs/httpapi"
	"github.com/akarso/shopanda/plugins/metaldogs/ports"
	"github.com/akarso/shopanda/plugins/metaldogs/testutil"
)

func httpSHA(b []byte) string {
	sum := sha256.Sum256(b)
	return application.ChecksumSHA256Prefix + hex.EncodeToString(sum[:])
}

var httpJPEG = []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 0x4a, 0x46, 0x49, 0x46}
var httpPNG = []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 1, 2}

type dAssetRepo struct {
	mu   sync.Mutex
	byID map[string]domain.Asset
}

func (m *dAssetRepo) Insert(_ context.Context, a domain.Asset) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.byID == nil {
		m.byID = map[string]domain.Asset{}
	}
	m.byID[a.ID] = a
	return nil
}
func (m *dAssetRepo) GetByID(_ context.Context, id string) (domain.Asset, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.byID[id]
	if !ok || a.DeletedAt != nil {
		return domain.Asset{}, false, nil
	}
	return a, true, nil
}
func (m *dAssetRepo) SoftDelete(_ context.Context, id string, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.byID[id]
	if !ok {
		return nil
	}
	if a.DeletedAt == nil {
		a.DeletedAt = &at
		m.byID[id] = a
	}
	return nil
}
func (m *dAssetRepo) BindOwnerRef(_ context.Context, assetID, ownerRef string, deleteAfter time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.byID[assetID]
	if !ok || a.DeletedAt != nil || a.Type != domain.AssetTypeSource || a.OwnerRef != "" {
		return ports.ErrAssetBindConflict
	}
	a.OwnerRef = ownerRef
	a.DeleteAfter = deleteAfter
	m.byID[assetID] = a
	return nil
}
func (m *dAssetRepo) ClearOwnerRef(_ context.Context, assetID, ownerRef string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.byID[assetID]
	if !ok || a.OwnerRef != ownerRef || a.DeletedAt != nil {
		return ports.ErrAssetBindConflict
	}
	a.OwnerRef = ""
	m.byID[assetID] = a
	return nil
}
func (m *dAssetRepo) ClearStorageKey(_ context.Context, assetID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.byID[assetID]
	if !ok || a.DeletedAt == nil {
		return fmt.Errorf("clear storage_key: not soft-deleted or missing")
	}
	a.StorageKey = ""
	m.byID[assetID] = a
	return nil
}

type dDesignRepo struct {
	mu     sync.Mutex
	byID   map[string]domain.Design
	assets *dAssetRepo
}

func (m *dDesignRepo) Insert(_ context.Context, d domain.Design) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.byID == nil {
		m.byID = map[string]domain.Design{}
	}
	cp := d
	cp.OwnerTokenHash = append([]byte(nil), d.OwnerTokenHash...)
	m.byID[d.ID] = cp
	return nil
}
func (m *dDesignRepo) GetByID(_ context.Context, id string) (domain.Design, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.byID[id]
	if !ok {
		return domain.Design{}, false, nil
	}
	cp := d
	cp.OwnerTokenHash = append([]byte(nil), d.OwnerTokenHash...)
	return cp, true, nil
}
func (m *dDesignRepo) UpdateEditable(_ context.Context, d domain.Design, expectedSource string, expectedUpdatedAt time.Time, deleteAfter time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, ok := m.byID[d.ID]
	if !ok || cur.SourceAssetID != expectedSource || !cur.UpdatedAt.Equal(expectedUpdatedAt) || !(domain.Design{Status: cur.Status}).EditableForPatch() {
		return ports.ErrDesignConflict
	}
	cur.Texts = d.Texts
	cur.SourceAssetID = d.SourceAssetID
	cur.Status = d.Status
	cur.UpdatedAt = d.UpdatedAt
	cur.ExpiresAt = d.ExpiresAt
	m.byID[d.ID] = cur
	if m.assets != nil {
		if a, ok := m.assets.byID[d.SourceAssetID]; ok && a.DeletedAt == nil {
			a.DeleteAfter = deleteAfter
			m.assets.byID[d.SourceAssetID] = a
		}
	}
	return nil
}
func (m *dDesignRepo) CreateBound(ctx context.Context, d domain.Design, deleteAfter time.Time) error {
	if err := m.Insert(ctx, d); err != nil {
		return err
	}
	return m.assets.BindOwnerRef(ctx, d.SourceAssetID, d.ID, deleteAfter)
}
func (m *dDesignRepo) ReplaceSource(ctx context.Context, d domain.Design, old string, expectedUpdatedAt time.Time, deleteAfter time.Time) (string, error) {
	oldKey := ""
	alreadyDeleted := false
	if old != "" && old != d.SourceAssetID {
		m.assets.mu.Lock()
		if a, ok := m.assets.byID[old]; ok {
			oldKey = a.StorageKey
			alreadyDeleted = a.DeletedAt != nil
		}
		m.assets.mu.Unlock()
		_ = m.assets.SoftDelete(ctx, old, d.UpdatedAt)
	}
	undoSoftDelete := func() {
		if alreadyDeleted || old == "" || old == d.SourceAssetID {
			return
		}
		m.assets.mu.Lock()
		if a, ok := m.assets.byID[old]; ok {
			a.DeletedAt = nil
			m.assets.byID[old] = a
		}
		m.assets.mu.Unlock()
	}
	if err := m.assets.BindOwnerRef(ctx, d.SourceAssetID, d.ID, deleteAfter); err != nil {
		undoSoftDelete()
		return "", err
	}
	if err := m.UpdateEditable(ctx, d, old, expectedUpdatedAt, deleteAfter); err != nil {
		_ = m.assets.ClearOwnerRef(ctx, d.SourceAssetID, d.ID)
		undoSoftDelete()
		return "", err
	}
	return oldKey, nil
}

type dBlob struct{ objects map[string][]byte }

func (m *dBlob) Put(_ context.Context, key string, r io.Reader, _ string) error {
	b, _ := io.ReadAll(r)
	if m.objects == nil {
		m.objects = map[string][]byte{}
	}
	m.objects[key] = b
	return nil
}
func (m *dBlob) Read(_ context.Context, key string) ([]byte, error) {
	b, ok := m.objects[key]
	if !ok {
		return nil, fmt.Errorf("missing")
	}
	return append([]byte(nil), b...), nil
}
func (m *dBlob) Head(_ context.Context, key string) error {
	if _, ok := m.objects[key]; !ok {
		return fmt.Errorf("missing")
	}
	return nil
}
func (m *dBlob) SignedGetURL(_ context.Context, key string, _ time.Duration) (string, error) {
	return "https://signed.example/" + key, nil
}
func (m *dBlob) Delete(_ context.Context, key string) error { delete(m.objects, key); return nil }

func designSvc(t *testing.T, tplID, uploadID string, tplStatus string) (*application.DesignService, string) {
	t.Helper()
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	key := "private/blobs/metaldogs/source/2026/11/" + uploadID + ".jpg"
	assets := &dAssetRepo{byID: map[string]domain.Asset{
		uploadID: {
			ID: uploadID, Type: domain.AssetTypeSource, StorageKey: key,
			MimeType: "image/jpeg", SizeBytes: 10, Width: 300, Height: 300, Checksum: "sha256:x",
			DeleteAfter: now.Add(time.Hour),
		},
	}}
	tpl := samplePublished(tplID, "head-front", "black_metal")
	tpl.Status = tplStatus
	tpl.Version = 3
	store := &tplMem{rows: map[string]domain.Template{tplID: tpl}}
	svc := &application.DesignService{
		Designs:   &dDesignRepo{assets: assets},
		Assets:    assets,
		Templates: &application.TemplateCatalog{Store: store},
		Store:     &dBlob{objects: map[string][]byte{key: {1}}},
		IDs:       ports.UUIDGenerator{},
		Clock:     ports.SystemClock{},
	}
	return svc, key
}

func TestDesigns_NonDefaultMaxAttempts(t *testing.T) {
	t.Parallel()
	tplID := "aaaaaaaa-bbbb-4ccc-8ddd-111111111111"
	uploadID := "aaaaaaaa-bbbb-4ccc-8ddd-222222222222"
	svc, _ := designSvc(t, tplID, uploadID, domain.TemplatePublished)
	svc.MaxAttempts = 5
	mux := http.NewServeMux()
	mux.Handle("POST /api/customizer/designs", httpapi.CreateDesign(svc))
	body, _ := json.Marshal(map[string]any{
		"template_id": tplID, "upload_id": uploadID, "texts": map[string]string{"dog_name": "Burek"},
	})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/customizer/designs", bytes.NewReader(body)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %d %s", rec.Code, rec.Body.String())
	}
	var created httpapi.DesignResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.MaxGenerationAttempts != 5 || created.GenerationAttemptsRemaining != 5 {
		t.Fatalf("%+v", created)
	}
}

func TestDesigns_GetRetryAfterCooldownAndLimit(t *testing.T) {
	t.Parallel()
	tplID := "aaaaaaaa-bbbb-4ccc-8ddd-aaaaaaaaaaa1"
	uploadID := "aaaaaaaa-bbbb-4ccc-8ddd-aaaaaaaaaaa2"
	svc, _ := designSvc(t, tplID, uploadID, domain.TemplatePublished)
	svc.MaxAttempts = 3
	svc.Cooldown = 30 * time.Second
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	svc.Clock = testutil.NewFakeClock(now)
	jobID := "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	finished := now.Add(-5 * time.Second)
	svc.Jobs = &dJobRepo{byID: map[string]domain.GenerationJob{
		jobID: {
			ID: jobID, Status: domain.JobSucceeded, Attempt: 1,
			QueuedAt: now.Add(-time.Minute), FinishedAt: &finished,
		},
	}}
	designs := svc.Designs.(*dDesignRepo)

	mux := http.NewServeMux()
	mux.Handle("POST /api/customizer/designs", httpapi.CreateDesign(svc))
	mux.Handle("GET /api/customizer/designs/{id}", httpapi.GetDesign(svc))

	body, _ := json.Marshal(map[string]any{
		"template_id": tplID, "upload_id": uploadID, "texts": map[string]string{"dog_name": "Burek"},
	})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/customizer/designs", bytes.NewReader(body)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %d %s", rec.Code, rec.Body.String())
	}
	var created httpapi.DesignResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	designs.mu.Lock()
	d := designs.byID[created.ID]
	d.Status = domain.DesignPreviewReady
	d.GenerationAttempts = 1
	d.LatestJobID = jobID
	designs.byID[created.ID] = d
	designs.mu.Unlock()
	svc.Jobs.(*dJobRepo).byID[jobID] = domain.GenerationJob{
		ID: jobID, DesignID: created.ID, Status: domain.JobSucceeded, Attempt: 1,
		QueuedAt: now.Add(-time.Minute), FinishedAt: &finished,
	}

	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/customizer/designs/"+created.ID, nil)
	req.Header.Set("Authorization", "Bearer "+created.OwnerToken)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("get %d %s", rec.Code, rec.Body.String())
	}
	var got httpapi.DesignResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.RetryAfter != 25 || got.GenerationAttemptsRemaining != 2 {
		t.Fatalf("cooldown get: %+v", got)
	}

	designs.mu.Lock()
	d = designs.byID[created.ID]
	d.GenerationAttempts = 3
	designs.byID[created.ID] = d
	designs.mu.Unlock()
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/customizer/designs/"+created.ID, nil)
	req.Header.Set("Authorization", "Bearer "+created.OwnerToken)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("limit get %d %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.RetryAfter != 0 || got.GenerationAttemptsRemaining != 0 {
		t.Fatalf("spent budget: %+v", got)
	}
}

func TestDesigns_GetRetryAfterActiveJobAndMissingLatest(t *testing.T) {
	t.Parallel()
	tplID := "aaaaaaaa-bbbb-4ccc-8ddd-aaaaaaaaaaa3"
	uploadID := "aaaaaaaa-bbbb-4ccc-8ddd-aaaaaaaaaaa4"
	svc, _ := designSvc(t, tplID, uploadID, domain.TemplatePublished)
	svc.MaxAttempts = 3
	svc.Cooldown = 30 * time.Second
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	svc.Clock = testutil.NewFakeClock(now)
	jobID := "cccccccc-cccc-4ccc-8ccc-dddddddddddd"
	svc.Jobs = &dJobRepo{byID: map[string]domain.GenerationJob{}}
	designs := svc.Designs.(*dDesignRepo)

	mux := http.NewServeMux()
	mux.Handle("POST /api/customizer/designs", httpapi.CreateDesign(svc))
	mux.Handle("GET /api/customizer/designs/{id}", httpapi.GetDesign(svc))
	mux.Handle("PATCH /api/customizer/designs/{id}", httpapi.PatchDesign(svc))

	body, _ := json.Marshal(map[string]any{
		"template_id": tplID, "upload_id": uploadID, "texts": map[string]string{"dog_name": "Burek"},
	})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/customizer/designs", bytes.NewReader(body)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %d %s", rec.Code, rec.Body.String())
	}
	var created httpapi.DesignResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	designs.mu.Lock()
	d := designs.byID[created.ID]
	d.Status = domain.DesignGenerating
	d.GenerationAttempts = 1
	d.LatestJobID = jobID
	designs.byID[created.ID] = d
	designs.mu.Unlock()
	svc.Jobs.(*dJobRepo).byID[jobID] = domain.GenerationJob{
		ID: jobID, DesignID: created.ID, Status: domain.JobQueued, Attempt: 1,
		QueuedAt: now.Add(-time.Second),
	}

	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/customizer/designs/"+created.ID, nil)
	req.Header.Set("Authorization", "Bearer "+created.OwnerToken)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("active get %d %s", rec.Code, rec.Body.String())
	}
	var got httpapi.DesignResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.RetryAfter != 30 {
		t.Fatalf("active job retry_after want 30 got %+v", got)
	}

	delete(svc.Jobs.(*dJobRepo).byID, jobID)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/customizer/designs/"+created.ID, nil)
	req.Header.Set("Authorization", "Bearer "+created.OwnerToken)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("missing latest get %d %s", rec.Code, rec.Body.String())
	}
	var errBody map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil {
		t.Fatal(err)
	}
	if errBody["error"] != application.DesignErrUnavailable {
		t.Fatalf("get error body: %v", errBody)
	}

	// Missing latest fails closed before UpdateEditable — texts must not change.
	designs.mu.Lock()
	d = designs.byID[created.ID]
	d.Status = domain.DesignPreviewReady
	designs.byID[created.ID] = d
	designs.mu.Unlock()

	patchBody, _ := json.Marshal(map[string]any{"texts": map[string]string{"dog_name": "Reksio"}})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPatch, "/api/customizer/designs/"+created.ID, bytes.NewReader(patchBody))
	req.Header.Set("Authorization", "Bearer "+created.OwnerToken)
	req.Header.Set("Content-Type", "application/json")
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("missing latest patch %d %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil {
		t.Fatal(err)
	}
	if errBody["error"] != application.DesignErrUnavailable {
		t.Fatalf("patch error body: %v", errBody)
	}
	designs.mu.Lock()
	if designs.byID[created.ID].Texts["dog_name"] != "Burek" {
		t.Fatalf("patch must not persist texts when cooldown preflight fails: %+v", designs.byID[created.ID].Texts)
	}
	designs.mu.Unlock()
}

func TestDesigns_CreateGetAuthPatch(t *testing.T) {
	t.Parallel()
	tplID := "aaaaaaaa-bbbb-4ccc-8ddd-111111111111"
	uploadID := "aaaaaaaa-bbbb-4ccc-8ddd-222222222222"
	svc, _ := designSvc(t, tplID, uploadID, domain.TemplatePublished)

	mux := http.NewServeMux()
	mux.Handle("POST /api/customizer/designs", httpapi.CreateDesign(svc))
	mux.Handle("GET /api/customizer/designs/{id}", httpapi.GetDesign(svc))
	mux.Handle("PATCH /api/customizer/designs/{id}", httpapi.PatchDesign(svc))

	body, _ := json.Marshal(map[string]any{
		"template_id": tplID,
		"upload_id":   uploadID,
		"texts":       map[string]string{"dog_name": "Burek"},
	})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/customizer/designs", bytes.NewReader(body)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %d %s", rec.Code, rec.Body.String())
	}
	var created httpapi.DesignResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.OwnerToken == "" || created.ID == "" || created.SourcePreviewURL == "" {
		t.Fatalf("%+v", created)
	}
	if created.GenerationAttempts != 0 || created.GenerationAttemptsRemaining != 3 || created.MaxGenerationAttempts != 3 || created.RetryAfter != 0 {
		t.Fatalf("attempt budget: %+v", created)
	}

	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/customizer/designs/"+created.ID, nil)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing bearer want 404 got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/customizer/designs/"+created.ID, nil)
	req.Header.Set("Authorization", "Bearer wrong")
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("wrong bearer want 404 got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/customizer/designs/"+created.ID+"?owner_token="+created.OwnerToken, nil)
	req.Header.Set("Authorization", "Bearer "+created.OwnerToken)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("token in query want 400 got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/customizer/designs/"+created.ID, nil)
	req.Header.Set("Authorization", "Bearer "+created.OwnerToken)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("get %d %s", rec.Code, rec.Body.String())
	}
	var got httpapi.DesignResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if got.OwnerToken != "" || !strings.Contains(got.SourcePreviewURL, "signed.example") {
		t.Fatalf("%+v", got)
	}

	patch, _ := json.Marshal(map[string]any{"texts": map[string]string{"dog_name": "Azor"}})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPatch, "/api/customizer/designs/"+created.ID, bytes.NewReader(patch))
	req.Header.Set("Authorization", "Bearer "+created.OwnerToken)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch %d %s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if got.Texts["dog_name"] != "Azor" {
		t.Fatalf("%+v", got)
	}
}

func TestDesigns_Create_UnpublishedTemplate(t *testing.T) {
	t.Parallel()
	tplID := "aaaaaaaa-bbbb-4ccc-8ddd-333333333333"
	uploadID := "aaaaaaaa-bbbb-4ccc-8ddd-444444444444"
	svc, _ := designSvc(t, tplID, uploadID, domain.TemplateDraft)
	body, _ := json.Marshal(map[string]any{
		"template_id": tplID, "upload_id": uploadID, "texts": map[string]string{"dog_name": "Burek"},
	})
	rec := httptest.NewRecorder()
	httpapi.CreateDesign(svc).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/customizer/designs", bytes.NewReader(body)))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	assertErrCode(t, rec, application.DesignErrTemplateUnavailable)
}

func TestDesigns_NilService(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	httpapi.CreateDesign(nil).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/customizer/designs", bytes.NewReader([]byte(`{}`))))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("%d", rec.Code)
	}
}

type failingJWTParser struct{ last string }

func (p *failingJWTParser) Parse(_ context.Context, token string) (identity.Identity, error) {
	p.last = token
	return identity.Identity{}, fmt.Errorf("%w: jwt: malformed token", platformauth.ErrNotCustomerToken)
}

func TestDesigns_AuthMiddlewareAllowsOwnerBearer(t *testing.T) {
	t.Parallel()
	tplID := "aaaaaaaa-bbbb-4ccc-8ddd-555555555555"
	uploadID := "aaaaaaaa-bbbb-4ccc-8ddd-666666666666"
	svc, _ := designSvc(t, tplID, uploadID, domain.TemplatePublished)

	mux := http.NewServeMux()
	mux.Handle("POST /api/customizer/designs", httpapi.CreateDesign(svc))
	mux.Handle("GET /api/customizer/designs/{id}", httpapi.GetDesign(svc))
	mux.Handle("PATCH /api/customizer/designs/{id}", httpapi.PatchDesign(svc))
	parser := &failingJWTParser{}
	handler := storefront.AuthMiddleware(parser)(mux)

	body, _ := json.Marshal(map[string]any{
		"template_id": tplID, "upload_id": uploadID, "texts": map[string]string{"dog_name": "Burek"},
	})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/customizer/designs", bytes.NewReader(body)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %d %s", rec.Code, rec.Body.String())
	}
	var created httpapi.DesignResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if created.OwnerToken == "" {
		t.Fatal("missing owner_token")
	}

	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/customizer/designs/"+created.ID, nil)
	req.Header.Set("Authorization", "Bearer "+created.OwnerToken)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("get through AuthMiddleware %d %s (parser last=%q)", rec.Code, rec.Body.String(), parser.last)
	}
	var got map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if got["error"] != nil {
		t.Fatalf("want design JSON, got %+v", got)
	}
	if parser.last != created.OwnerToken {
		t.Fatalf("parser last=%q, want owner token", parser.last)
	}

	patch, _ := json.Marshal(map[string]any{"texts": map[string]string{"dog_name": "Azor"}})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPatch, "/api/customizer/designs/"+created.ID, bytes.NewReader(patch))
	req.Header.Set("Authorization", "bearer "+created.OwnerToken) // case-insensitive scheme
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch %d %s", rec.Code, rec.Body.String())
	}
	var patchResp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &patchResp)
	if patchResp["error"] != nil {
		t.Fatalf("shopanda error shape: %+v", patchResp)
	}
}

func TestDesigns_Create_BadUUIDsAndMalformedJSON(t *testing.T) {
	t.Parallel()
	tplID := "aaaaaaaa-bbbb-4ccc-8ddd-777777777777"
	uploadID := "aaaaaaaa-bbbb-4ccc-8ddd-888888888888"
	svc, _ := designSvc(t, tplID, uploadID, domain.TemplatePublished)

	rec := httptest.NewRecorder()
	httpapi.CreateDesign(svc).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/customizer/designs", bytes.NewReader([]byte(`{`))))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("malformed json %d", rec.Code)
	}

	body, _ := json.Marshal(map[string]any{
		"template_id": "not-a-uuid", "upload_id": uploadID, "texts": map[string]string{"dog_name": "Burek"},
	})
	rec = httptest.NewRecorder()
	httpapi.CreateDesign(svc).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/customizer/designs", bytes.NewReader(body)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad template_id %d %s", rec.Code, rec.Body.String())
	}
}

func TestDesigns_Patch_InvalidTransitionAndUploadAlreadyAttached(t *testing.T) {
	t.Parallel()
	tplID := "aaaaaaaa-bbbb-4ccc-8ddd-999999999991"
	uploadID := "aaaaaaaa-bbbb-4ccc-8ddd-999999999992"
	svc, key := designSvc(t, tplID, uploadID, domain.TemplatePublished)
	assets := svc.Assets.(*dAssetRepo)
	designs := svc.Designs.(*dDesignRepo)

	mux := http.NewServeMux()
	mux.Handle("POST /api/customizer/designs", httpapi.CreateDesign(svc))
	mux.Handle("GET /api/customizer/designs/{id}", httpapi.GetDesign(svc))
	mux.Handle("PATCH /api/customizer/designs/{id}", httpapi.PatchDesign(svc))

	body, _ := json.Marshal(map[string]any{
		"template_id": tplID, "upload_id": uploadID, "texts": map[string]string{"dog_name": "Burek"},
	})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/customizer/designs", bytes.NewReader(body)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %d %s", rec.Code, rec.Body.String())
	}
	var created httpapi.DesignResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || created.OwnerToken == "" {
		t.Fatalf("create body: %v %+v", err, created)
	}

	designs.mu.Lock()
	d := designs.byID[created.ID]
	d.Status = domain.DesignGenerating
	designs.byID[created.ID] = d
	designs.mu.Unlock()

	patch, _ := json.Marshal(map[string]any{"texts": map[string]string{"dog_name": "Azor"}})
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/api/customizer/designs/"+created.ID, bytes.NewReader(patch))
	req.Header.Set("Authorization", "Bearer "+created.OwnerToken)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("want 409 got %d %s", rec.Code, rec.Body.String())
	}
	assertErrCode(t, rec, application.DesignErrInvalidTransition)

	designs.mu.Lock()
	d = designs.byID[created.ID]
	d.Status = domain.DesignDraft
	designs.byID[created.ID] = d
	designs.mu.Unlock()
	other := "aaaaaaaa-bbbb-4ccc-8ddd-999999999993"
	assets.mu.Lock()
	assets.byID[other] = domain.Asset{
		ID: other, Type: domain.AssetTypeSource, StorageKey: key + ".2",
		MimeType: "image/jpeg", SizeBytes: 1, Width: 300, Height: 300, Checksum: "sha256:y",
		OwnerRef: "other-design", DeleteAfter: time.Now().Add(time.Hour),
	}
	assets.mu.Unlock()
	patch, _ = json.Marshal(map[string]any{"upload_id": other})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPatch, "/api/customizer/designs/"+created.ID, bytes.NewReader(patch))
	req.Header.Set("Authorization", "Bearer "+created.OwnerToken)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("want 422 got %d %s", rec.Code, rec.Body.String())
	}
	assertErrCode(t, rec, application.DesignErrUploadAlreadyAttached)
}

type dJobRepo struct {
	byID map[string]domain.GenerationJob
}

func (r *dJobRepo) Insert(context.Context, domain.GenerationJob) error { return nil }
func (r *dJobRepo) GetByID(_ context.Context, id string) (domain.GenerationJob, bool, error) {
	j, ok := r.byID[id]
	return j, ok, nil
}
func (r *dJobRepo) GetByIdempotency(context.Context, string, string) (domain.GenerationJob, bool, error) {
	return domain.GenerationJob{}, false, nil
}
func (r *dJobRepo) GetActiveByDesign(context.Context, string) (domain.GenerationJob, bool, error) {
	return domain.GenerationJob{}, false, nil
}
func (r *dJobRepo) BeginGenerating(context.Context, domain.GenerationJob, domain.Design, time.Time, int, string) error {
	return nil
}
func (r *dJobRepo) ClaimForWork(context.Context, string, time.Duration) (domain.GenerationJob, error) {
	return domain.GenerationJob{}, nil
}
func (r *dJobRepo) ClaimLeaseExpired(context.Context, string, time.Duration) (bool, error) {
	return false, nil
}
func (r *dJobRepo) InvalidateClaim(context.Context, string) error              { return nil }
func (r *dJobRepo) Update(context.Context, domain.GenerationJob, string) error { return nil }
func (r *dJobRepo) PersistArtwork(context.Context, domain.GenerationJob, domain.Asset) ([]ports.DeletedBlobRef, error) {
	return nil, nil
}
func (r *dJobRepo) CompleteSuccess(context.Context, domain.GenerationJob, domain.Asset, domain.Design) ([]ports.DeletedBlobRef, error) {
	return nil, nil
}
func (r *dJobRepo) FinalizeSuccess(context.Context, domain.GenerationJob, domain.Design, domain.Asset) ([]ports.DeletedBlobRef, error) {
	return nil, nil
}
func (r *dJobRepo) CompleteFailure(context.Context, domain.GenerationJob, domain.Design) error {
	return nil
}
func (r *dJobRepo) FailActive(context.Context, string, string, string, string, int64, time.Time) error {
	return nil
}

type dVersionRepo struct {
	mu       sync.Mutex
	byID     map[string]domain.DesignVersion
	byDesign map[string]string
	designs  *dDesignRepo
	assets   *dAssetRepo
}

func (r *dVersionRepo) GetByID(_ context.Context, id string) (domain.DesignVersion, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	v, ok := r.byID[id]
	return v, ok, nil
}
func (r *dVersionRepo) GetByDesignID(_ context.Context, designID string) (domain.DesignVersion, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	id, ok := r.byDesign[designID]
	if !ok {
		return domain.DesignVersion{}, false, nil
	}
	return r.byID[id], true, nil
}
func (r *dVersionRepo) MarkProductionPreparing(context.Context, string) error {
	return fmt.Errorf("metaldogs: production transition not supported")
}

func (r *dVersionRepo) MarkProductionFailed(context.Context, string, string) error {
	return fmt.Errorf("metaldogs: production transition not supported")
}

func (r *dVersionRepo) CommitProductionReady(context.Context, string, domain.Asset) error {
	return fmt.Errorf("metaldogs: production transition not supported")
}

func (r *dVersionRepo) ApproveBound(_ context.Context, d domain.Design, v domain.DesignVersion) error {
	if d.ID == "" || v.DesignID != d.ID || d.ApprovedVersionID != v.ID {
		return fmt.Errorf("id mismatch")
	}
	r.designs.mu.Lock()
	cur, ok := r.designs.byID[d.ID]
	if !ok || cur.Status != domain.DesignPreviewReady {
		r.designs.mu.Unlock()
		return ports.ErrDesignConflict
	}
	r.designs.mu.Unlock()
	if r.assets != nil {
		r.assets.mu.Lock()
		art, aok := r.assets.byID[v.ArtworkAssetID]
		r.assets.mu.Unlock()
		if !aok || art.DeletedAt != nil || art.Type != domain.AssetTypeArtwork ||
			art.OwnerRef != d.ID || art.Checksum != v.ArtworkChecksum {
			return ports.ErrDesignConflict
		}
	}
	r.mu.Lock()
	if r.byID == nil {
		r.byID = map[string]domain.DesignVersion{}
		r.byDesign = map[string]string{}
	}
	if _, exists := r.byDesign[v.DesignID]; exists {
		r.mu.Unlock()
		return ports.ErrDesignConflict
	}
	r.byID[v.ID] = v
	r.byDesign[v.DesignID] = v.ID
	r.mu.Unlock()
	r.designs.mu.Lock()
	defer r.designs.mu.Unlock()
	cur = r.designs.byID[d.ID]
	if cur.Status != domain.DesignPreviewReady {
		r.mu.Lock()
		delete(r.byID, v.ID)
		delete(r.byDesign, v.DesignID)
		r.mu.Unlock()
		return ports.ErrDesignConflict
	}
	cur.Status = domain.DesignApproved
	cur.ApprovedVersionID = v.ID
	cur.UpdatedAt = d.UpdatedAt
	cur.ExpiresAt = d.ExpiresAt
	r.designs.byID[d.ID] = cur
	return nil
}

func TestDesigns_ApproveAndClone(t *testing.T) {
	t.Parallel()
	tplID := "aaaaaaaa-bbbb-4ccc-8ddd-aaaa11111111"
	uploadID := "aaaaaaaa-bbbb-4ccc-8ddd-aaaa22222222"
	artID := "aaaaaaaa-bbbb-4ccc-8ddd-aaaa33333333"
	jobID := "aaaaaaaa-bbbb-4ccc-8ddd-aaaa55555555"
	svc, key := designSvc(t, tplID, uploadID, domain.TemplatePublished)
	assets := svc.Assets.(*dAssetRepo)
	designs := svc.Designs.(*dDesignRepo)
	store := svc.Store.(*dBlob)
	// Replace create stub bytes with sniffable JPEG + matching metadata.
	store.objects[key] = append([]byte(nil), httpJPEG...)
	assets.mu.Lock()
	src := assets.byID[uploadID]
	src.SizeBytes = int64(len(httpJPEG))
	src.Checksum = httpSHA(httpJPEG)
	assets.byID[uploadID] = src
	assets.mu.Unlock()

	jobs := &dJobRepo{byID: map[string]domain.GenerationJob{}}
	versions := &dVersionRepo{designs: designs, assets: assets}
	svc.Jobs = jobs
	svc.Versions = versions
	svc.EnqueuePrepare = func(context.Context, string, string) error { return nil }
	svc.IDs = ports.UUIDGenerator{}

	mux := http.NewServeMux()
	mux.Handle("POST /api/customizer/designs", httpapi.CreateDesign(svc))
	mux.Handle("PATCH /api/customizer/designs/{id}", httpapi.PatchDesign(svc))
	mux.Handle("POST /api/customizer/designs/{id}/approve", httpapi.ApproveDesign(svc))
	mux.Handle("POST /api/customizer/designs/{id}/clone", httpapi.CloneDesign(svc))

	body, _ := json.Marshal(map[string]any{
		"template_id": tplID, "upload_id": uploadID, "texts": map[string]string{"dog_name": "Burek"},
	})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/customizer/designs", bytes.NewReader(body)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %d %s", rec.Code, rec.Body.String())
	}
	var created httpapi.DesignResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/customizer/designs/"+created.ID+"/approve", nil)
	req.Header.Set("Authorization", "Bearer "+created.OwnerToken)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("draft approve want 409 got %d %s", rec.Code, rec.Body.String())
	}
	assertErrCode(t, rec, application.DesignErrInvalidTransition)

	designs.mu.Lock()
	d := designs.byID[created.ID]
	d.Status = domain.DesignPreviewReady
	d.LatestJobID = jobID
	designs.byID[created.ID] = d
	designs.mu.Unlock()
	artKey := key + ".art"
	store.objects[artKey] = append([]byte(nil), httpPNG...)
	assets.mu.Lock()
	assets.byID[artID] = domain.Asset{
		ID: artID, Type: domain.AssetTypeArtwork, OwnerRef: created.ID, StorageKey: artKey,
		MimeType: "image/png", SizeBytes: int64(len(httpPNG)), Width: 64, Height: 64,
		Checksum: httpSHA(httpPNG), DeleteAfter: time.Now().Add(time.Hour),
	}
	assets.mu.Unlock()
	jobs.byID[jobID] = domain.GenerationJob{
		ID: jobID, DesignID: created.ID, Status: domain.JobSucceeded,
		ArtworkAssetID: artID, Provider: "fake", Model: "m", PromptVersion: "pv1",
		ParametersJSON: []byte(`{}`),
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/customizer/designs/"+created.ID+"/approve", nil)
	req.Header.Set("Authorization", "Bearer "+created.OwnerToken)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("approve %d %s", rec.Code, rec.Body.String())
	}
	var approved httpapi.ApproveResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &approved); err != nil {
		t.Fatal(err)
	}
	if approved.Design.Status != domain.DesignApproved || approved.Version.ID == "" || approved.Version.ArtworkAssetID != artID {
		t.Fatalf("%+v", approved)
	}
	verID := approved.Version.ID

	patch, _ := json.Marshal(map[string]any{"texts": map[string]string{"dog_name": "Azor"}})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPatch, "/api/customizer/designs/"+created.ID, bytes.NewReader(patch))
	req.Header.Set("Authorization", "Bearer "+created.OwnerToken)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("patch approved want 409 got %d %s", rec.Code, rec.Body.String())
	}
	assertErrCode(t, rec, application.DesignErrInvalidTransition)

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/customizer/designs/"+created.ID+"/approve", nil)
	req.Header.Set("Authorization", "Bearer "+created.OwnerToken)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("idempotent approve %d %s", rec.Code, rec.Body.String())
	}
	var again httpapi.ApproveResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &again)
	if again.Version.ID != verID {
		t.Fatalf("version %q want %q", again.Version.ID, verID)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/customizer/designs/"+created.ID+"/clone", nil)
	req.Header.Set("Authorization", "Bearer "+created.OwnerToken)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("clone %d %s", rec.Code, rec.Body.String())
	}
	var cloned httpapi.DesignResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &cloned); err != nil {
		t.Fatal(err)
	}
	if cloned.ID == created.ID || cloned.OwnerToken == "" || cloned.Status != domain.DesignDraft {
		t.Fatalf("%+v", cloned)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/customizer/designs/"+created.ID+"/clone", nil)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("no bearer clone want 404 got %d", rec.Code)
	}
}

type countdownDJobRepo struct {
	inner     *dJobRepo
	failAfter int
	n         int
	mu        sync.Mutex
}

func (r *countdownDJobRepo) GetByID(ctx context.Context, id string) (domain.GenerationJob, bool, error) {
	r.mu.Lock()
	r.n++
	n := r.n
	r.mu.Unlock()
	if n > r.failAfter {
		return domain.GenerationJob{}, false, nil
	}
	return r.inner.GetByID(ctx, id)
}
func (r *countdownDJobRepo) Insert(ctx context.Context, j domain.GenerationJob) error {
	return r.inner.Insert(ctx, j)
}
func (r *countdownDJobRepo) GetByIdempotency(ctx context.Context, designID, key string) (domain.GenerationJob, bool, error) {
	return r.inner.GetByIdempotency(ctx, designID, key)
}
func (r *countdownDJobRepo) GetActiveByDesign(ctx context.Context, designID string) (domain.GenerationJob, bool, error) {
	return r.inner.GetActiveByDesign(ctx, designID)
}
func (r *countdownDJobRepo) BeginGenerating(ctx context.Context, j domain.GenerationJob, d domain.Design, at time.Time, expectedAttempts int, expectedLatestJobID string) error {
	return r.inner.BeginGenerating(ctx, j, d, at, expectedAttempts, expectedLatestJobID)
}
func (r *countdownDJobRepo) ClaimForWork(ctx context.Context, id string, lease time.Duration) (domain.GenerationJob, error) {
	return r.inner.ClaimForWork(ctx, id, lease)
}
func (r *countdownDJobRepo) ClaimLeaseExpired(ctx context.Context, id string, lease time.Duration) (bool, error) {
	return r.inner.ClaimLeaseExpired(ctx, id, lease)
}
func (r *countdownDJobRepo) InvalidateClaim(ctx context.Context, id string) error {
	return r.inner.InvalidateClaim(ctx, id)
}
func (r *countdownDJobRepo) Update(ctx context.Context, j domain.GenerationJob, expected string) error {
	return r.inner.Update(ctx, j, expected)
}
func (r *countdownDJobRepo) PersistArtwork(ctx context.Context, j domain.GenerationJob, artwork domain.Asset) ([]ports.DeletedBlobRef, error) {
	return r.inner.PersistArtwork(ctx, j, artwork)
}
func (r *countdownDJobRepo) CompleteSuccess(ctx context.Context, j domain.GenerationJob, mockup domain.Asset, design domain.Design) ([]ports.DeletedBlobRef, error) {
	return r.inner.CompleteSuccess(ctx, j, mockup, design)
}
func (r *countdownDJobRepo) FinalizeSuccess(ctx context.Context, j domain.GenerationJob, design domain.Design, mockup domain.Asset) ([]ports.DeletedBlobRef, error) {
	return r.inner.FinalizeSuccess(ctx, j, design, mockup)
}
func (r *countdownDJobRepo) CompleteFailure(ctx context.Context, j domain.GenerationJob, design domain.Design) error {
	return r.inner.CompleteFailure(ctx, j, design)
}
func (r *countdownDJobRepo) FailActive(ctx context.Context, id, designID, terminalReason, errorCode string, claimToken int64, at time.Time) error {
	return r.inner.FailActive(ctx, id, designID, terminalReason, errorCode, claimToken, at)
}

type failIDAssetRepo struct {
	inner  *dAssetRepo
	failID string
	err    error
}

func (r *failIDAssetRepo) Insert(ctx context.Context, a domain.Asset) error {
	return r.inner.Insert(ctx, a)
}
func (r *failIDAssetRepo) GetByID(ctx context.Context, id string) (domain.Asset, bool, error) {
	if id == r.failID {
		return domain.Asset{}, false, r.err
	}
	return r.inner.GetByID(ctx, id)
}
func (r *failIDAssetRepo) SoftDelete(ctx context.Context, id string, at time.Time) error {
	return r.inner.SoftDelete(ctx, id, at)
}
func (r *failIDAssetRepo) BindOwnerRef(ctx context.Context, assetID, ownerRef string, deleteAfter time.Time) error {
	return r.inner.BindOwnerRef(ctx, assetID, ownerRef, deleteAfter)
}
func (r *failIDAssetRepo) ClearOwnerRef(ctx context.Context, assetID, ownerRef string) error {
	return r.inner.ClearOwnerRef(ctx, assetID, ownerRef)
}
func (r *failIDAssetRepo) ClearStorageKey(ctx context.Context, assetID string) error {
	return r.inner.ClearStorageKey(ctx, assetID)
}

func TestDesigns_Get_ArtworkLookup503NoDesign(t *testing.T) {
	t.Parallel()
	tplID := "aaaaaaaa-bbbb-4ccc-8ddd-aaaa11111111"
	uploadID := "aaaaaaaa-bbbb-4ccc-8ddd-aaaa22222222"
	artID := "aaaaaaaa-bbbb-4ccc-8ddd-aaaa33333333"
	jobID := "aaaaaaaa-bbbb-4ccc-8ddd-aaaa55555555"
	svc, key := designSvc(t, tplID, uploadID, domain.TemplatePublished)
	assets := svc.Assets.(*dAssetRepo)
	designs := svc.Designs.(*dDesignRepo)
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	svc.Clock = testutil.NewFakeClock(now)
	svc.Cooldown = 0
	finished := now.Add(-time.Minute)
	boom := errors.New("postgres dial timeout")

	mux := http.NewServeMux()
	mux.Handle("POST /api/customizer/designs", httpapi.CreateDesign(svc))
	mux.Handle("GET /api/customizer/designs/{id}", httpapi.GetDesign(svc))

	body, _ := json.Marshal(map[string]any{
		"template_id": tplID, "upload_id": uploadID, "texts": map[string]string{"dog_name": "Burek"},
	})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/customizer/designs", bytes.NewReader(body)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %d %s", rec.Code, rec.Body.String())
	}
	var created httpapi.DesignResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	assets.mu.Lock()
	assets.byID[artID] = domain.Asset{
		ID: artID, Type: domain.AssetTypeArtwork, OwnerRef: created.ID, StorageKey: key + ".art",
		MimeType: "image/png", SizeBytes: 1, Checksum: "sha256:art", DeleteAfter: now.Add(time.Hour),
	}
	assets.mu.Unlock()
	designs.mu.Lock()
	d := designs.byID[created.ID]
	d.Status = domain.DesignPreviewReady
	d.LatestJobID = jobID
	d.GenerationAttempts = 1
	designs.byID[created.ID] = d
	designs.mu.Unlock()
	svc.Jobs = &dJobRepo{byID: map[string]domain.GenerationJob{
		jobID: {
			ID: jobID, DesignID: created.ID, Status: domain.JobSucceeded, Attempt: 1,
			ArtworkAssetID: artID, FinishedAt: &finished,
		},
	}}
	svc.Assets = &failIDAssetRepo{inner: assets, failID: artID, err: boom}

	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/customizer/designs/"+created.ID, nil)
	req.Header.Set("Authorization", "Bearer "+created.OwnerToken)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("want 503 got %d %s", rec.Code, rec.Body.String())
	}
	var errBody map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil {
		t.Fatal(err)
	}
	if errBody["error"] != application.DesignErrUnavailable {
		t.Fatalf("body=%+v", errBody)
	}
	if errBody["design_id"] != created.ID || errBody["job_id"] != jobID {
		t.Fatalf("want design_id/job_id, body=%+v", errBody)
	}
	if _, ok := errBody["design"]; ok {
		t.Fatalf("GET artwork I/O 503 must omit design: %+v", errBody)
	}
}

func TestDesigns_Approve_SourceLookupAfterCommit500NoVersionID(t *testing.T) {
	t.Parallel()
	tplID := "aaaaaaaa-bbbb-4ccc-8ddd-bbbb11111113"
	uploadID := "aaaaaaaa-bbbb-4ccc-8ddd-bbbb22222224"
	artID := "aaaaaaaa-bbbb-4ccc-8ddd-bbbb33333335"
	jobID := "aaaaaaaa-bbbb-4ccc-8ddd-bbbb55555557"
	svc, key := designSvc(t, tplID, uploadID, domain.TemplatePublished)
	assets := svc.Assets.(*dAssetRepo)
	designs := svc.Designs.(*dDesignRepo)
	store := svc.Store.(*dBlob)
	store.objects[key] = append([]byte(nil), httpJPEG...)
	assets.mu.Lock()
	src := assets.byID[uploadID]
	src.SizeBytes = int64(len(httpJPEG))
	src.Checksum = httpSHA(httpJPEG)
	assets.byID[uploadID] = src
	assets.mu.Unlock()
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	svc.Clock = testutil.NewFakeClock(now)
	finished := now.Add(-time.Minute)
	innerJobs := &dJobRepo{byID: map[string]domain.GenerationJob{}}
	versions := &dVersionRepo{designs: designs, assets: assets}
	svc.Jobs, svc.Versions = innerJobs, versions
	svc.EnqueuePrepare = func(context.Context, string, string) error { return nil }
	svc.IDs = ports.UUIDGenerator{}
	// Fail source GetByID only — artwork load before ApproveBound still succeeds.
	svc.Assets = &failIDAssetRepo{inner: assets, failID: uploadID, err: errors.New("postgres dial timeout")}

	mux := http.NewServeMux()
	mux.Handle("POST /api/customizer/designs", httpapi.CreateDesign(svc))
	mux.Handle("POST /api/customizer/designs/{id}/approve", httpapi.ApproveDesign(svc))

	// Create uses soft preview path; temporarily restore Assets for create bind/preview soft-fail.
	svc.Assets = assets
	body, _ := json.Marshal(map[string]any{
		"template_id": tplID, "upload_id": uploadID, "texts": map[string]string{"dog_name": "Burek"},
	})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/customizer/designs", bytes.NewReader(body)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %d %s", rec.Code, rec.Body.String())
	}
	var created httpapi.DesignResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	designs.mu.Lock()
	d := designs.byID[created.ID]
	d.Status = domain.DesignPreviewReady
	d.LatestJobID = jobID
	d.GenerationAttempts = 1
	designs.byID[created.ID] = d
	designs.mu.Unlock()
	artKey := key + ".art"
	store.objects[artKey] = append([]byte(nil), httpPNG...)
	assets.mu.Lock()
	assets.byID[artID] = domain.Asset{
		ID: artID, Type: domain.AssetTypeArtwork, OwnerRef: created.ID, StorageKey: artKey,
		MimeType: "image/png", SizeBytes: int64(len(httpPNG)), Checksum: httpSHA(httpPNG),
		DeleteAfter: time.Now().Add(time.Hour),
	}
	assets.mu.Unlock()
	innerJobs.byID[jobID] = domain.GenerationJob{
		ID: jobID, DesignID: created.ID, Status: domain.JobSucceeded, ArtworkAssetID: artID,
		Provider: "fake", Model: "m", PromptVersion: "pv1", ParametersJSON: []byte(`{}`),
		FinishedAt: &finished,
	}
	svc.Assets = &failIDAssetRepo{inner: assets, failID: uploadID, err: errors.New("postgres dial timeout")}

	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/customizer/designs/"+created.ID+"/approve", nil)
	req.Header.Set("Authorization", "Bearer "+created.OwnerToken)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("want 500 got %d %s", rec.Code, rec.Body.String())
	}
	var errBody map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil {
		t.Fatal(err)
	}
	if errBody["error"] != "internal_error" {
		t.Fatalf("body=%+v", errBody)
	}
	if _, ok := errBody["version_id"]; ok {
		t.Fatalf("source I/O 500 must omit version_id: %+v", errBody)
	}
	d2, ok := designs.byID[created.ID]
	if !ok || d2.Status != domain.DesignApproved || d2.ApprovedVersionID == "" {
		t.Fatalf("approve must still commit: %+v", d2)
	}
}

func TestDesigns_Approve_ViewFail503HasVersionIDNoDesign(t *testing.T) {
	t.Parallel()
	tplID := "aaaaaaaa-bbbb-4ccc-8ddd-bbbb11111112"
	uploadID := "aaaaaaaa-bbbb-4ccc-8ddd-bbbb22222223"
	artID := "aaaaaaaa-bbbb-4ccc-8ddd-bbbb33333334"
	jobID := "aaaaaaaa-bbbb-4ccc-8ddd-bbbb55555556"
	svc, key := designSvc(t, tplID, uploadID, domain.TemplatePublished)
	assets := svc.Assets.(*dAssetRepo)
	designs := svc.Designs.(*dDesignRepo)
	store := svc.Store.(*dBlob)
	store.objects[key] = append([]byte(nil), httpJPEG...)
	assets.mu.Lock()
	src := assets.byID[uploadID]
	src.SizeBytes = int64(len(httpJPEG))
	src.Checksum = httpSHA(httpJPEG)
	assets.byID[uploadID] = src
	assets.mu.Unlock()
	innerJobs := &dJobRepo{byID: map[string]domain.GenerationJob{}}
	jobs := &countdownDJobRepo{inner: innerJobs, failAfter: 1} // approve load ok; view cooldown missing
	versions := &dVersionRepo{designs: designs, assets: assets}
	svc.Jobs, svc.Versions = jobs, versions
	svc.Cooldown = 30 * time.Second
	svc.MaxAttempts = 3
	svc.EnqueuePrepare = func(context.Context, string, string) error { return nil }
	svc.IDs = ports.UUIDGenerator{}
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	svc.Clock = testutil.NewFakeClock(now)
	finished := now.Add(-time.Minute)

	mux := http.NewServeMux()
	mux.Handle("POST /api/customizer/designs", httpapi.CreateDesign(svc))
	mux.Handle("POST /api/customizer/designs/{id}/approve", httpapi.ApproveDesign(svc))

	body, _ := json.Marshal(map[string]any{
		"template_id": tplID, "upload_id": uploadID, "texts": map[string]string{"dog_name": "Burek"},
	})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/customizer/designs", bytes.NewReader(body)))
	var created httpapi.DesignResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &created)

	designs.mu.Lock()
	d := designs.byID[created.ID]
	d.Status = domain.DesignPreviewReady
	d.LatestJobID = jobID
	d.GenerationAttempts = 1
	designs.byID[created.ID] = d
	designs.mu.Unlock()
	artKey := key + ".art"
	store.objects[artKey] = append([]byte(nil), httpPNG...)
	assets.mu.Lock()
	assets.byID[artID] = domain.Asset{
		ID: artID, Type: domain.AssetTypeArtwork, OwnerRef: created.ID, StorageKey: artKey,
		MimeType: "image/png", SizeBytes: int64(len(httpPNG)), Checksum: httpSHA(httpPNG),
		DeleteAfter: time.Now().Add(time.Hour),
	}
	assets.mu.Unlock()
	innerJobs.byID[jobID] = domain.GenerationJob{
		ID: jobID, DesignID: created.ID, Status: domain.JobSucceeded, ArtworkAssetID: artID,
		Provider: "fake", Model: "m", PromptVersion: "pv1", ParametersJSON: []byte(`{}`),
		FinishedAt: &finished,
	}

	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/customizer/designs/"+created.ID+"/approve", nil)
	req.Header.Set("Authorization", "Bearer "+created.OwnerToken)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("want 503 got %d %s", rec.Code, rec.Body.String())
	}
	var errBody map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &errBody)
	if errBody["error"] != application.DesignErrUnavailable {
		t.Fatalf("body=%+v", errBody)
	}
	if errBody["version_id"] == nil || errBody["version_id"] == "" {
		t.Fatalf("want version_id, body=%+v", errBody)
	}
	if _, ok := errBody["design"]; ok {
		t.Fatalf("view-fail 503 must omit design: %+v", errBody)
	}
}

func TestDesigns_Approve_EnqueueFail503(t *testing.T) {
	t.Parallel()
	tplID := "aaaaaaaa-bbbb-4ccc-8ddd-bbbb11111111"
	uploadID := "aaaaaaaa-bbbb-4ccc-8ddd-bbbb22222222"
	artID := "aaaaaaaa-bbbb-4ccc-8ddd-bbbb33333333"
	jobID := "aaaaaaaa-bbbb-4ccc-8ddd-bbbb55555555"
	svc, key := designSvc(t, tplID, uploadID, domain.TemplatePublished)
	assets := svc.Assets.(*dAssetRepo)
	designs := svc.Designs.(*dDesignRepo)
	store := svc.Store.(*dBlob)
	store.objects[key] = append([]byte(nil), httpJPEG...)
	assets.mu.Lock()
	src := assets.byID[uploadID]
	src.SizeBytes = int64(len(httpJPEG))
	src.Checksum = httpSHA(httpJPEG)
	assets.byID[uploadID] = src
	assets.mu.Unlock()
	jobs := &dJobRepo{byID: map[string]domain.GenerationJob{}}
	versions := &dVersionRepo{designs: designs, assets: assets}
	svc.Jobs, svc.Versions = jobs, versions
	svc.EnqueuePrepare = func(context.Context, string, string) error { return errors.New("queue down") }
	svc.IDs = ports.UUIDGenerator{}

	mux := http.NewServeMux()
	mux.Handle("POST /api/customizer/designs", httpapi.CreateDesign(svc))
	mux.Handle("POST /api/customizer/designs/{id}/approve", httpapi.ApproveDesign(svc))

	body, _ := json.Marshal(map[string]any{
		"template_id": tplID, "upload_id": uploadID, "texts": map[string]string{"dog_name": "Burek"},
	})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/customizer/designs", bytes.NewReader(body)))
	var created httpapi.DesignResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &created)

	designs.mu.Lock()
	d := designs.byID[created.ID]
	d.Status = domain.DesignPreviewReady
	d.LatestJobID = jobID
	designs.byID[created.ID] = d
	designs.mu.Unlock()
	artKey := key + ".art"
	store.objects[artKey] = append([]byte(nil), httpPNG...)
	assets.mu.Lock()
	assets.byID[artID] = domain.Asset{
		ID: artID, Type: domain.AssetTypeArtwork, OwnerRef: created.ID, StorageKey: artKey,
		MimeType: "image/png", SizeBytes: int64(len(httpPNG)), Checksum: httpSHA(httpPNG),
		DeleteAfter: time.Now().Add(time.Hour),
	}
	assets.mu.Unlock()
	jobs.byID[jobID] = domain.GenerationJob{
		ID: jobID, DesignID: created.ID, Status: domain.JobSucceeded, ArtworkAssetID: artID,
		Provider: "fake", Model: "m", PromptVersion: "pv1", ParametersJSON: []byte(`{}`),
	}

	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/customizer/designs/"+created.ID+"/approve", nil)
	req.Header.Set("Authorization", "Bearer "+created.OwnerToken)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("want 503 got %d %s", rec.Code, rec.Body.String())
	}
	var errBody map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &errBody)
	if errBody["error"] != application.DesignErrUnavailable || errBody["version_id"] == nil || errBody["version_id"] == "" {
		t.Fatalf("body=%+v", errBody)
	}
}

// Text errors name the field and the reason; the body never repeats the text or the word.
func TestDesigns_Create_InvalidTextBody(t *testing.T) {
	t.Parallel()
	tplID := "aaaaaaaa-bbbb-4ccc-8ddd-555555555555"
	uploadID := "aaaaaaaa-bbbb-4ccc-8ddd-666666666666"
	svc, _ := designSvc(t, tplID, uploadID, domain.TemplatePublished)
	body, _ := json.Marshal(map[string]any{
		"template_id": tplID, "upload_id": uploadID, "texts": map[string]string{"dog_name": "Kurwa"},
	})
	rec := httptest.NewRecorder()
	httpapi.CreateDesign(svc).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/customizer/designs", bytes.NewReader(body)))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"error":"invalid_texts","field":"dog_name","reason":"blocked_word"}` {
		t.Fatalf("body = %s", got)
	}
}

func TestDesigns_Create_InvalidTeeColourBody(t *testing.T) {
	t.Parallel()
	tplID := "aaaaaaaa-bbbb-4ccc-8ddd-555555555555"
	uploadID := "aaaaaaaa-bbbb-4ccc-8ddd-666666666666"
	for tee, want := range map[string]string{
		"red":   `{"error":"invalid_tee_colour","reason":"unknown"}`,
		"white": `{"error":"invalid_tee_colour","reason":"unavailable"}`, // no black prompt
	} {
		svc, _ := designSvc(t, tplID, uploadID, domain.TemplatePublished)
		body, _ := json.Marshal(map[string]any{
			"template_id": tplID, "upload_id": uploadID, "texts": map[string]string{"dog_name": "Burek"}, "tee_colour": tee,
		})
		rec := httptest.NewRecorder()
		httpapi.CreateDesign(svc).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/customizer/designs", bytes.NewReader(body)))
		if rec.Code != http.StatusUnprocessableEntity || strings.TrimSpace(rec.Body.String()) != want {
			t.Fatalf("%s: %d %s", tee, rec.Code, rec.Body.String())
		}
	}
}

func TestDesigns_Create_ShowsTeeColour(t *testing.T) {
	t.Parallel()
	tplID := "aaaaaaaa-bbbb-4ccc-8ddd-555555555555"
	uploadID := "aaaaaaaa-bbbb-4ccc-8ddd-666666666666"
	for _, tc := range []struct {
		body map[string]any
		want string
	}{
		{map[string]any{"tee_colour": "black"}, `"tee_colour":"black"`},
		{map[string]any{}, `"tee_colour":null`},
	} {
		svc, _ := designSvc(t, tplID, uploadID, domain.TemplatePublished)
		tc.body["template_id"], tc.body["upload_id"], tc.body["texts"] = tplID, uploadID, map[string]string{"dog_name": "Burek"}
		body, _ := json.Marshal(tc.body)
		rec := httptest.NewRecorder()
		httpapi.CreateDesign(svc).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/customizer/designs", bytes.NewReader(body)))
		if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), tc.want) {
			t.Fatalf("%v: %d %s", tc.body, rec.Code, rec.Body.String())
		}
	}
}

// Tee colour values are exact (C8 review): no trimming, so " black " is unknown.
func TestDesigns_Create_TeeColourIsExact(t *testing.T) {
	t.Parallel()
	tplID := "aaaaaaaa-bbbb-4ccc-8ddd-555555555555"
	uploadID := "aaaaaaaa-bbbb-4ccc-8ddd-666666666666"
	svc, _ := designSvc(t, tplID, uploadID, domain.TemplatePublished)
	body, _ := json.Marshal(map[string]any{
		"template_id": tplID, "upload_id": uploadID, "texts": map[string]string{"dog_name": "Burek"}, "tee_colour": " black ",
	})
	rec := httptest.NewRecorder()
	httpapi.CreateDesign(svc).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/customizer/designs", bytes.NewReader(body)))
	if rec.Code != http.StatusUnprocessableEntity || strings.TrimSpace(rec.Body.String()) != `{"error":"invalid_tee_colour","reason":"unknown"}` {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}

// PATCH has no way to unset the tee colour: an explicit null is refused, not ignored (C8 review).
func TestDesigns_Patch_NullTeeColourRefused(t *testing.T) {
	t.Parallel()
	tplID := "aaaaaaaa-bbbb-4ccc-8ddd-555555555555"
	uploadID := "aaaaaaaa-bbbb-4ccc-8ddd-666666666666"
	svc, _ := designSvc(t, tplID, uploadID, domain.TemplatePublished)
	mux := http.NewServeMux()
	mux.Handle("POST /api/customizer/designs", httpapi.CreateDesign(svc))
	mux.Handle("PATCH /api/customizer/designs/{id}", httpapi.PatchDesign(svc))
	body, _ := json.Marshal(map[string]any{
		"template_id": tplID, "upload_id": uploadID, "texts": map[string]string{"dog_name": "Burek"}, "tee_colour": "black",
	})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/customizer/designs", bytes.NewReader(body)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %d %s", rec.Code, rec.Body.String())
	}
	var created httpapi.DesignResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	for _, patch := range []string{`{"tee_colour":null}`, `{"texts":{"dog_name":"Rex"},"tee_colour":null}`} {
		rec = httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPatch, "/api/customizer/designs/"+created.ID, strings.NewReader(patch))
		req.Header.Set("Authorization", "Bearer "+created.OwnerToken)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnprocessableEntity || strings.TrimSpace(rec.Body.String()) != `{"error":"invalid_tee_colour","reason":"missing"}` {
			t.Fatalf("%s: %d %s", patch, rec.Code, rec.Body.String())
		}
	}
	// The design is untouched: texts and tee colour as created.
	d := svc.Designs.(*dDesignRepo).byID[created.ID]
	if d.TeeColour != domain.TeeBlack || d.Texts["dog_name"] != "Burek" {
		t.Fatalf("design changed: %+v", d)
	}
}
