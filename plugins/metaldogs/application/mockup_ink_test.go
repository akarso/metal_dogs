package application_test

import (
	"bytes"
	"context"
	"image/png"
	"testing"

	"github.com/akarso/shopanda/plugins/metaldogs/domain"
	"github.com/akarso/shopanda/plugins/metaldogs/generation/mockup"
)

// mockupLuma reads the stored mockup of a job on the tee, centred above the print area.
func mockupLuma(t *testing.T, jobs *genJobRepo, assets *designAssetRepo, store *designBlobStore, jobID string) uint32 {
	t.Helper()
	job, _, _ := jobs.GetByID(context.Background(), jobID)
	if job.Status != domain.JobSucceeded || job.MockupAssetID == "" {
		t.Fatalf("want succeeded with mockup: %+v", job)
	}
	a, ok, _ := assets.GetByID(context.Background(), job.MockupAssetID)
	if !ok {
		t.Fatal("mockup asset missing")
	}
	img, err := png.Decode(bytes.NewReader(store.objects[a.StorageKey]))
	if err != nil {
		t.Fatal(err)
	}
	pa := mockup.DefaultPrintArea()
	r, g, b, _ := img.At(pa.X+pa.Width/2, pa.Y/2).RGBA()
	return (r>>8 + g>>8 + b>>8) / 3
}

func TestGenerateWorker_MockupFollowsInk(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		tee       string
		clearInk  bool
		wantLight bool
	}{
		{"white ink on the black tee", domain.TeeBlack, false, false},
		{"black ink on the white tee", domain.TeeWhite, false, true},
		{"job before C8 (no ink) on the black tee", domain.TeeBlack, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc, worker, _, jobs, designID, token := teeGenFixture(t, tc.tee)
			view, err := svc.RequestGenerate(context.Background(), designID, token, "k", "")
			if err != nil {
				t.Fatal(err)
			}
			if tc.clearInk {
				jobs.mu.Lock()
				j := jobs.byID[view.ID]
				j.Ink = ""
				jobs.byID[view.ID] = j
				jobs.mu.Unlock()
			}
			if err := worker.Process(context.Background(), view.ID, designID, 1); err != nil {
				t.Fatal(err)
			}
			assets := worker.Assets.(*designAssetRepo)
			store := worker.Store.(*designBlobStore)
			luma := mockupLuma(t, jobs, assets, store, view.ID)
			if tc.wantLight != (luma > 200) || (!tc.wantLight && luma >= 50) {
				t.Fatalf("tee luma above the print area = %d, want light=%v", luma, tc.wantLight)
			}
		})
	}
}

// The resume path (artwork stored, mockup not) picks the base by the job's ink too.
func TestGenerateWorker_ResumeMockupFollowsInk(t *testing.T) {
	t.Parallel()
	svc, worker, _, jobs, designID, token := teeGenFixture(t, domain.TeeWhite)
	view, err := svc.RequestGenerate(context.Background(), designID, token, "k", "")
	if err != nil {
		t.Fatal(err)
	}
	store := worker.Store.(*designBlobStore)
	failStore := &failMockupPutStore{inner: store, fail: true}
	worker.Store = failStore
	if err := worker.Process(context.Background(), view.ID, designID, 1); err == nil {
		t.Fatal("want transient mockup put failure")
	}
	failStore.fail = false
	if err := worker.Process(context.Background(), view.ID, designID, 2); err != nil {
		t.Fatalf("resume: %v", err)
	}
	if luma := mockupLuma(t, jobs, worker.Assets.(*designAssetRepo), store, view.ID); luma <= 200 {
		t.Fatalf("black ink after resume: tee luma %d, want the white tee", luma)
	}
}
