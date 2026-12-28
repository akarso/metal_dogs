package postgres_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/akarso/shopanda/plugins/metaldogs/adapters/postgres"
	"github.com/akarso/shopanda/plugins/metaldogs/application"
	"github.com/akarso/shopanda/plugins/metaldogs/domain"
	"github.com/akarso/shopanda/plugins/metaldogs/ports"
	"github.com/akarso/shopanda/plugins/metaldogs/testutil"
)

type nopBlobStore struct{}

func (nopBlobStore) Put(context.Context, string, io.Reader, string) error { return nil }
func (nopBlobStore) Read(context.Context, string) ([]byte, error)         { return nil, nil }
func (nopBlobStore) Head(context.Context, string) error                   { return nil }
func (nopBlobStore) SignedGetURL(context.Context, string, time.Duration) (string, error) {
	return "https://signed.example/x", nil
}
func (nopBlobStore) Delete(context.Context, string) error { return nil }

// barrierRepo holds every CreateBound until n callers reached it: all of them looked the upload
// up as free, so they really race in Postgres.
type barrierRepo struct {
	ports.DesignRepository
	arrived sync.WaitGroup
}

func (r *barrierRepo) CreateBound(ctx context.Context, d domain.Design, deleteAfter time.Time) error {
	r.arrived.Done()
	r.arrived.Wait()
	return r.DesignRepository.CreateBound(ctx, d, deleteAfter)
}

// Retries racing in parallel (a phone resending while the first request is still in flight):
// one creates the design, every other gets the same design back.
func TestDesignCreate_ConcurrentRetriesWithOneTokenMakeOneDesign(t *testing.T) {
	db := testutil.OpenIsolated(t, "design_create_replay")
	ctx := context.Background()
	cat := &application.TemplateCatalog{Store: postgres.NewTemplateStore(db), IDs: ports.UUIDGenerator{}}
	if _, err := cat.LoadDraft(ctx, filepath.Join("..", "..", "templates", "head-front-blackmetal.yaml")); err != nil {
		t.Fatal(err)
	}
	tpl, err := cat.Publish(ctx, "head-front-blackmetal", 0)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	assets := postgres.NewAssetRepo(db)
	uploadID := "aaaaaaaa-bbbb-4ccc-8ddd-0000000000c3"
	if err := assets.Insert(ctx, domain.Asset{
		ID: uploadID, Type: domain.AssetTypeSource,
		StorageKey: "private/blobs/metaldogs/source/2026/12/" + uploadID + ".jpg",
		MimeType:   "image/jpeg", SizeBytes: 1, Width: 300, Height: 300,
		Checksum: application.ChecksumSHA256Prefix + "ab", CreatedAt: now, DeleteAfter: now.Add(2 * time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	const n = 8
	repo := &barrierRepo{DesignRepository: postgres.NewDesignRepo(db)}
	repo.arrived.Add(n)
	svc := &application.DesignService{
		Designs: repo, Assets: assets, Templates: cat,
		Store: nopBlobStore{}, IDs: ports.UUIDGenerator{}, Clock: ports.SystemClock{},
	}
	black := domain.TeeBlack
	in := application.CreateInput{
		TemplateID: tpl.ID, UploadID: uploadID, TeeColour: &black,
		Texts:      map[string]string{"dog_name": "Burek", "bottom_title": tpl.TextFields.Editable[1].Options[0]},
		OwnerToken: base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32)),
	}

	views := make([]application.DesignView, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			views[i], errs[i] = svc.Create(ctx, in)
		}()
	}
	wg.Wait()
	fresh := 0
	for i := range n {
		if errs[i] != nil {
			t.Fatalf("request %d: %v", i, errs[i])
		}
		if views[i].ID != views[0].ID {
			t.Fatalf("request %d made design %s, want %s", i, views[i].ID, views[0].ID)
		}
		if !views[i].Replayed {
			fresh++
		}
	}
	if fresh != 1 {
		t.Fatalf("%d requests created a design, want 1", fresh)
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM metaldogs_designs WHERE source_asset_id = $1`, uploadID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("designs on the upload: %d err=%v", count, err)
	}
}
