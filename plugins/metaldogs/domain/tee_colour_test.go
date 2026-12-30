package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/akarso/shopanda/plugins/metaldogs/domain"
)

func TestInkFor(t *testing.T) {
	t.Parallel()
	if ink, err := domain.InkFor(domain.TeeBlack); err != nil || ink != domain.InkWhite {
		t.Fatalf("black tee: %q %v", ink, err)
	}
	if ink, err := domain.InkFor(domain.TeeWhite); err != nil || ink != domain.InkBlack {
		t.Fatalf("white tee: %q %v", ink, err)
	}
	for _, bad := range []string{"", "red", "Black"} {
		var e *domain.ErrInvalidTeeColour
		if _, err := domain.InkFor(bad); !errors.As(err, &e) {
			t.Fatalf("InkFor(%q) err = %v", bad, err)
		}
	}
	var e *domain.ErrInvalidTeeColour
	if _, err := domain.InkFor(""); !errors.As(err, &e) || e.Reason != domain.TeeReasonMissing {
		t.Fatalf("empty: %v", err)
	}
	if _, err := domain.InkFor("red"); !errors.As(err, &e) || e.Reason != domain.TeeReasonUnknown {
		t.Fatalf("red: %v", err)
	}
}

func TestEffectiveTeeColourAndInk(t *testing.T) {
	t.Parallel()
	if domain.EffectiveTeeColour("") != domain.TeeBlack || domain.EffectiveTeeColour(domain.TeeWhite) != domain.TeeWhite {
		t.Fatal("EffectiveTeeColour")
	}
	if domain.EffectiveInk("") != domain.InkWhite || domain.EffectiveInk(domain.InkBlack) != domain.InkBlack {
		t.Fatal("EffectiveInk")
	}
}

func TestDesign_ApplyTeeColour(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		from, want string
	}{
		{domain.DesignDraft, domain.DesignDraft},
		{domain.DesignPreviewReady, domain.DesignDraft},
		{domain.DesignGenerationFailed, domain.DesignDraft},
	} {
		d := domain.Design{Status: tc.from, TeeColour: domain.TeeBlack}
		if err := d.ApplyTeeColour(domain.TeeWhite, at); err != nil || d.TeeColour != domain.TeeWhite || d.Status != tc.want || !d.UpdatedAt.Equal(at) {
			t.Fatalf("from %s: %+v err=%v", tc.from, d, err)
		}
	}
	// Colour back: black → white → black still discards the preview. The old
	// artwork is not restored; the shopper generates again (C8 review ruling).
	back := domain.Design{Status: domain.DesignPreviewReady, TeeColour: domain.TeeBlack}
	if err := back.ApplyTeeColour(domain.TeeWhite, at); err != nil {
		t.Fatal(err)
	}
	if err := back.ApplyTeeColour(domain.TeeBlack, at); err != nil || back.Status != domain.DesignDraft || back.TeeColour != domain.TeeBlack {
		t.Fatalf("colour back: %+v err=%v", back, err)
	}
	// Same value: no status change, no touch.
	d := domain.Design{Status: domain.DesignPreviewReady, TeeColour: domain.TeeWhite}
	if err := d.ApplyTeeColour(domain.TeeWhite, at); err != nil || d.Status != domain.DesignPreviewReady || !d.UpdatedAt.IsZero() {
		t.Fatalf("same value: %+v err=%v", d, err)
	}
	for _, st := range []string{domain.DesignApproved, domain.DesignGenerating, domain.DesignOrdered, domain.DesignExpired} {
		d := domain.Design{Status: st, TeeColour: domain.TeeBlack}
		var tr *domain.ErrInvalidTransition
		if err := d.ApplyTeeColour(domain.TeeWhite, at); !errors.As(err, &tr) || d.TeeColour != domain.TeeBlack {
			t.Fatalf("%s: err=%v tee=%q", st, err, d.TeeColour)
		}
	}
	d = domain.Design{Status: domain.DesignDraft}
	var e *domain.ErrInvalidTeeColour
	if err := d.ApplyTeeColour("red", at); !errors.As(err, &e) || e.Reason != domain.TeeReasonUnknown || d.TeeColour != "" {
		t.Fatalf("unknown: %v %+v", err, d)
	}
}

func TestGenerationJob_InputMatchesInk(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		jobInk, ink string
		want        bool
	}{
		{"", domain.InkWhite, true},
		{domain.InkWhite, "", true},
		{"", domain.InkBlack, false},
		{domain.InkBlack, domain.InkBlack, true},
		{domain.InkWhite, domain.InkBlack, false},
	} {
		j := domain.NewQueuedJob("j", "d", "k", "fake", 1, at, "", "src", 2, "dg", tc.jobInk)
		if j.Ink != tc.jobInk {
			t.Fatalf("NewQueuedJob ink = %q", j.Ink)
		}
		if got := j.InputMatches("src", 2, "dg", tc.ink); got != tc.want {
			t.Errorf("job %q vs %q = %v, want %v", tc.jobInk, tc.ink, got, tc.want)
		}
	}
}

func TestDesignVersionAndSnapshotCarryTeeColour(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	v, err := domain.NewDesignVersion("v", "d", "t", 1, nil, "a", "sha256:a", "fake", "m", "pv", nil, domain.TeeWhite, at)
	if err != nil || v.TeeColour != domain.TeeWhite {
		t.Fatalf("version: %+v %v", v, err)
	}
	if _, err := domain.NewDesignVersion("v", "d", "t", 1, nil, "a", "sha256:a", "fake", "m", "pv", nil, "red", at); err == nil {
		t.Fatal("version with unknown tee colour must fail")
	}
	s, err := domain.NewOrderDesignSnapshot("o", "va", "d", "v", "SKU", "slug", 1, nil, "fake", "m", "pv", "a", "sha256:a", "", "", domain.TeeWhite, at)
	if err != nil || s.TeeColour != domain.TeeWhite {
		t.Fatalf("snapshot: %+v %v", s, err)
	}
	if _, err := domain.NewOrderDesignSnapshot("o", "va", "d", "v", "SKU", "slug", 1, nil, "fake", "m", "pv", "a", "sha256:a", "", "", "red", at); err == nil {
		t.Fatal("snapshot with unknown tee colour must fail")
	}
	// Rows written before C8 carry no tee colour; they read as black.
	old, err := domain.NewOrderDesignSnapshot("o", "va", "d", "v", "SKU", "slug", 1, nil, "fake", "m", "pv", "a", "sha256:a", "", "", "", at)
	if err != nil || domain.EffectiveTeeColour(old.TeeColour) != domain.TeeBlack {
		t.Fatalf("pre-C8 snapshot: %+v %v", old, err)
	}
}

// One rule for "which ink goes with this stored tee": approve, replay and the
// artwork export all use it, so they cannot drift (C8 review).
func TestInkForStoredTee(t *testing.T) {
	cases := map[string]string{
		"":              domain.InkWhite, // written before C8: black tee
		domain.TeeBlack: domain.InkWhite,
		domain.TeeWhite: domain.InkBlack,
	}
	for tee, want := range cases {
		if got, err := domain.InkForStoredTee(tee); err != nil || got != want {
			t.Fatalf("InkForStoredTee(%q) = %q err=%v, want %q", tee, got, err, want)
		}
	}
	// A value the database CHECK refuses is an error, never a silent "" ink.
	var e *domain.ErrInvalidTeeColour
	if got, err := domain.InkForStoredTee("red"); !errors.As(err, &e) || got != "" {
		t.Fatalf("unknown stored tee: %q err=%v", got, err)
	}
}

func TestTeeColourOnSale(t *testing.T) {
	for tee, want := range map[string]bool{"": true, domain.TeeBlack: true, domain.TeeWhite: false} {
		if got := domain.TeeColourOnSale(tee); got != want {
			t.Fatalf("TeeColourOnSale(%q) = %v", tee, got)
		}
	}
}

func TestVariantTeeColour(t *testing.T) {
	t.Parallel()
	ok := map[string]string{
		"MDOGS-TEE-BLK-M":   domain.TeeBlack,
		"MDOGS-TEE-WHT-XXL": domain.TeeWhite,
		"MDOGS-TEE-BLK-S":   domain.TeeBlack,
	}
	for sku, want := range ok {
		if got, found := domain.VariantTeeColour(sku); !found || got != want {
			t.Fatalf("VariantTeeColour(%q) = %q, %v", sku, got, found)
		}
	}
	for _, sku := range []string{"MDOGS-TEE-M", "mdogs-tee-blk-m", " MDOGS-TEE-BLK-M", "MDOGS-TEE-BLK-M ", "MDOGS-TEE-RED-M", "MDOGS-TEE-BLK-", "MDOGS-TEE-BLK-M-X", "XMDOGS-TEE-BLK-M", ""} {
		if got, found := domain.VariantTeeColour(sku); found || got != "" {
			t.Fatalf("VariantTeeColour(%q) = %q, %v; want none", sku, got, found)
		}
	}
}

func TestTeeSKU(t *testing.T) {
	t.Parallel()
	got, err := domain.TeeSKU("MDOGS-TEE", domain.TeeBlack, "S")
	if err != nil || got != "MDOGS-TEE-BLK-S" {
		t.Fatalf("black = %q, %v", got, err)
	}
	got, err = domain.TeeSKU("MDOGS-TEE", domain.TeeWhite, "XXL")
	if err != nil || got != "MDOGS-TEE-WHT-XXL" {
		t.Fatalf("white = %q, %v", got, err)
	}
	var invalid *domain.ErrInvalidTeeColour
	if _, err := domain.TeeSKU("MDOGS-TEE", "red", "S"); !errors.As(err, &invalid) {
		t.Fatalf("red err = %v", err)
	}
}
