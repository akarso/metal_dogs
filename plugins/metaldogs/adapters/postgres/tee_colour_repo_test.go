package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/akarso/shopanda/plugins/metaldogs/adapters/postgres"
	"github.com/akarso/shopanda/plugins/metaldogs/domain"
	"github.com/akarso/shopanda/plugins/metaldogs/ports"
	"github.com/akarso/shopanda/plugins/metaldogs/testutil"
)

// C8: tee colour on designs, versions and snapshots, ink on jobs. NULL (rows written
// before C8) reads back as "", which the domain reads as black tee / white ink.
func TestTeeColourAndInkColumns(t *testing.T) {
	db := testutil.OpenIsolated(t, "tee_colour_ink")
	ctx := context.Background()
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	designs := postgres.NewDesignRepo(db)
	assets := postgres.NewAssetRepo(db)
	jobs := postgres.NewGenerationJobRepo(db)

	// Design: NULL reads as "", UpdateEditable persists a change.
	const designID, sourceID = "b1000000-0000-4000-8000-000000000001", "a1000000-0000-4000-8000-000000000001"
	seedDesignForJobs(t, designs, assets, designID, sourceID, now)
	d, ok, err := designs.GetByID(ctx, designID)
	if err != nil || !ok || d.TeeColour != "" {
		t.Fatalf("new design tee=%q ok=%v err=%v", d.TeeColour, ok, err)
	}
	prevUpdated := d.UpdatedAt
	if err := d.ApplyTeeColour(domain.TeeWhite, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := designs.UpdateEditable(ctx, d, sourceID, prevUpdated, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := designs.GetByID(ctx, designID); got.TeeColour != domain.TeeWhite {
		t.Fatalf("after update tee=%q", got.TeeColour)
	}
	if _, err := db.ExecContext(ctx, `UPDATE metaldogs_designs SET tee_colour = 'red' WHERE id = $1`, designID); err == nil {
		t.Fatal("CHECK must refuse tee_colour 'red'")
	}

	// Job: ink round trip; NULL reads as "".
	j := domain.NewQueuedJob("c1000000-0000-4000-8000-000000000001", designID, "k1", "fake", 1, now, "", sourceID, 1, "dg", domain.InkBlack)
	if err := jobs.Insert(ctx, j); err != nil {
		t.Fatal(err)
	}
	if got, _, err := jobs.GetByID(ctx, j.ID); err != nil || got.Ink != domain.InkBlack {
		t.Fatalf("job ink=%q err=%v", got.Ink, err)
	}
	// A second design: one active job per design.
	const design2, source2 = "b1000000-0000-4000-8000-000000000002", "a1000000-0000-4000-8000-000000000002"
	seedDesignForJobs(t, designs, assets, design2, source2, now)
	old := domain.NewQueuedJob("c1000000-0000-4000-8000-000000000002", design2, "k2", "fake", 1, now, "", source2, 1, "dg", "")
	if err := jobs.Insert(ctx, old); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := jobs.GetByID(ctx, old.ID); got.Ink != "" || domain.EffectiveInk(got.Ink) != domain.InkWhite {
		t.Fatalf("pre-C8 job ink=%q", got.Ink)
	}
	if _, err := db.ExecContext(ctx, `UPDATE metaldogs_generation_jobs SET ink = 'red' WHERE id = $1`, j.ID); err == nil {
		t.Fatal("CHECK must refuse ink 'red'")
	}

	// Version: seeded without a tee colour reads ""; a white one round-trips.
	seeded := seedApprovedVersion(t, db, "7")
	versions := postgres.NewDesignVersionRepo(db)
	if v, _, err := versions.GetByID(ctx, seeded.versionID); err != nil || v.TeeColour != "" {
		t.Fatalf("pre-C8 version tee=%q err=%v", v.TeeColour, err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE metaldogs_design_versions SET tee_colour = 'red' WHERE id = $1`, seeded.versionID); err == nil {
		t.Fatal("CHECK (or append-only trigger) must refuse tee_colour 'red'")
	}
	white := seedApprovedVersionWithTee(t, db, "8", domain.TeeWhite)
	if v, _, err := versions.GetByID(ctx, white.versionID); err != nil || v.TeeColour != domain.TeeWhite {
		t.Fatalf("version tee=%q err=%v", v.TeeColour, err)
	}
	if d, _, err := designs.GetByID(ctx, white.designID); err != nil || d.TeeColour != domain.TeeWhite {
		t.Fatalf("CreateBound tee=%q err=%v", d.TeeColour, err)
	}

	// Snapshot: round trip and NULL.
	snaps := postgres.NewOrderDesignSnapshotRepo(db)
	for i, tee := range []string{domain.TeeWhite, ""} {
		variant := []string{"e1000000-0000-4000-8000-000000000001", "e1000000-0000-4000-8000-000000000002"}[i]
		s, err := domain.NewOrderDesignSnapshot(
			"f1000000-0000-4000-8000-000000000001", variant, designID, seeded.versionID, "SKU",
			"slug", 1, map[string]string{"dog_name": "Burek"}, "fake", "m", "pv",
			"d1000000-0000-4000-8000-000000000001", "sha256:a", "", "", tee, now,
		)
		if err != nil {
			t.Fatal(err)
		}
		if written, err := snaps.Insert(ctx, s); err != nil || !written {
			t.Fatalf("snapshot insert %q: %v %v", tee, written, err)
		}
		got, _, err := snaps.Get(ctx, s.OrderID, variant)
		if err != nil || got.TeeColour != tee {
			t.Fatalf("snapshot tee=%q want %q err=%v", got.TeeColour, tee, err)
		}
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO metaldogs_order_design_snapshots
		(order_id, variant_id, design_id, design_version_id, sku, template_slug, template_version, texts,
		 provider, model, prompt_version, artwork_asset_id, artwork_checksum, created_at, tee_colour)
		VALUES ('f1000000-0000-4000-8000-000000000001','e1000000-0000-4000-8000-000000000003',$1,$2,'SKU','slug',1,'{}',
		 'fake','m','pv','d1000000-0000-4000-8000-000000000001','sha256:a',now(),'red')`, designID, seeded.versionID); err == nil {
		t.Fatal("CHECK must refuse snapshot tee_colour 'red'")
	}
}

// Review fix: a PATCH that changes the tee colour after generate read the design must not
// let the job start with the old ink (the worker draws the job's ink, approve copies the
// design's tee colour).
func TestBeginGenerating_RefusesTeeChangedSinceRead(t *testing.T) {
	db := testutil.OpenIsolated(t, "begin_generating_tee")
	ctx := context.Background()
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	designs := postgres.NewDesignRepo(db)
	assets := postgres.NewAssetRepo(db)
	jobs := postgres.NewGenerationJobRepo(db)
	const designID, sourceID = "b2000000-0000-4000-8000-000000000001", "a2000000-0000-4000-8000-000000000001"
	seedDesignForJobs(t, designs, assets, designID, sourceID, now)
	if _, err := db.ExecContext(ctx, `UPDATE metaldogs_designs SET tee_colour = 'black' WHERE id = $1`, designID); err != nil {
		t.Fatal(err)
	}
	read, _, err := designs.GetByID(ctx, designID) // generate reads: black tee, white ink
	if err != nil {
		t.Fatal(err)
	}
	// A concurrent PATCH commits a white tee.
	if _, err := db.ExecContext(ctx, `UPDATE metaldogs_designs SET tee_colour = 'white' WHERE id = $1`, designID); err != nil {
		t.Fatal(err)
	}
	const jobID = "c2000000-0000-4000-8000-000000000001"
	attempts, latest := read.GenerationAttempts, read.LatestJobID
	if err := read.RequestGeneration(jobID, 3, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	j := domain.NewQueuedJob(jobID, designID, "k", "fake", read.GenerationAttempts, now, "", sourceID, 1, "dg", domain.InkWhite)
	if err := jobs.BeginGenerating(ctx, j, read, now.Add(time.Hour), attempts, latest); err != ports.ErrDesignConflict {
		t.Fatalf("BeginGenerating err = %v, want ErrDesignConflict", err)
	}
	if _, ok, _ := jobs.GetByID(ctx, jobID); ok {
		t.Fatal("no job may be left behind")
	}
}
