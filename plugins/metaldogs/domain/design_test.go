package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/akarso/shopanda/plugins/metaldogs/domain"
)

func TestDesignStatuses_GoldenADR0006(t *testing.T) {
	t.Parallel()
	want := []string{
		"draft", "generating", "generation_failed", "preview_ready",
		"approved", "ordered", "expired",
	}
	if len(domain.DesignStatuses) != len(want) {
		t.Fatalf("len=%d want %d", len(domain.DesignStatuses), len(want))
	}
	for i := range want {
		if domain.DesignStatuses[i] != want[i] {
			t.Fatalf("[%d]=%q want %q", i, domain.DesignStatuses[i], want[i])
		}
	}
}

func TestDesign_AssertEditable(t *testing.T) {
	t.Parallel()
	cases := []struct {
		status string
		ok     bool
	}{
		{domain.DesignDraft, true},
		{domain.DesignGenerationFailed, true},
		{domain.DesignPreviewReady, true},
		{domain.DesignGenerating, false},
		{domain.DesignApproved, false},
		{domain.DesignOrdered, false},
		{domain.DesignExpired, false},
	}
	for _, tc := range cases {
		d := domain.Design{Status: tc.status}
		err := d.AssertEditable("UpdateTexts")
		if tc.ok && err != nil {
			t.Fatalf("status %s: %v", tc.status, err)
		}
		if !tc.ok {
			var it *domain.ErrInvalidTransition
			if !errors.As(err, &it) {
				t.Fatalf("status %s: want invalid_transition, got %v", tc.status, err)
			}
		}
	}
}

func TestDesign_ApplyTexts_ResetsPreviewToDraft(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	d := domain.Design{Status: domain.DesignPreviewReady, Texts: map[string]string{"dog_name": "A"}}
	if err := d.ApplyTexts(map[string]string{"dog_name": "Burek"}, now); err != nil {
		t.Fatal(err)
	}
	if d.Status != domain.DesignDraft || d.Texts["dog_name"] != "Burek" || !d.UpdatedAt.Equal(now) {
		t.Fatalf("%+v", d)
	}
}

func TestValidateDesignTexts(t *testing.T) {
	t.Parallel()
	editable := []domain.TextFieldSpec{{
		Key: "dog_name", MaxLength: 12, AllowedCharset: "latin_polish",
	}}
	fixed := map[string]string{"tagline": "METAL"}
	var policy domain.TextPolicy
	out, err := domain.ValidateDesignTexts(editable, fixed, map[string]string{"dog_name": " Burek "}, policy)
	if err != nil || out["dog_name"] != "Burek" || out["tagline"] != "METAL" {
		t.Fatalf("out=%v err=%v", out, err)
	}
	for name, tc := range map[string]struct {
		editable []domain.TextFieldSpec
		input    map[string]string
		field    string
		reason   string
	}{
		"unknown key": {editable, map[string]string{"dog_name": "Burek", "extra": "x"}, "", domain.TextReasonUnknownKey},
		"fixed key":   {editable, map[string]string{"dog_name": "Burek", "tagline": "x"}, "tagline", domain.TextReasonFixedKey},
		"missing key": {editable, map[string]string{}, "dog_name", domain.TextReasonMissing},
		"empty":       {editable, map[string]string{"dog_name": "  "}, "dog_name", domain.TextReasonMissing},
		"too long":    {editable, map[string]string{"dog_name": "Burekburekbur"}, "dog_name", domain.TextReasonTooLong},
		"latin ł": {[]domain.TextFieldSpec{{Key: "dog_name", MaxLength: 12, AllowedCharset: "latin"}},
			map[string]string{"dog_name": "Burekł"}, "dog_name", domain.TextReasonCharset},
		"ascii !": {[]domain.TextFieldSpec{{Key: "dog_name", MaxLength: 6, AllowedCharset: "ascii"}},
			map[string]string{"dog_name": "Burek!"}, "dog_name", domain.TextReasonCharset},
	} {
		_, err := domain.ValidateDesignTexts(tc.editable, fixed, tc.input, policy)
		assertTextErr(t, name, err, tc.field, tc.reason)
	}
	if _, err := domain.ValidateDesignTexts(editable, fixed, map[string]string{"dog_name": "ąćęłńóśźżOK"}, policy); err != nil {
		t.Fatalf("polish: %v", err)
	}
	if _, err := domain.ValidateDesignTexts([]domain.TextFieldSpec{{Key: "dog_name", MaxLength: 12, AllowedCharset: "latin"}},
		nil, map[string]string{"dog_name": "León"}, policy); err != nil {
		t.Fatalf("latin should allow ó: %v", err)
	}
}

func assertTextErr(t *testing.T, name string, err error, field, reason string) {
	t.Helper()
	var te *domain.ErrInvalidTexts
	if !errors.As(err, &te) || te.Field != field || te.Reason != reason {
		t.Fatalf("%s: err = %#v, want field %q reason %q", name, err, field, reason)
	}
}

func bottomTitleSpecs(allowCustom bool) []domain.TextFieldSpec {
	return []domain.TextFieldSpec{
		{Key: "dog_name", Role: domain.RoleTopName, MaxLength: 12, AllowedCharset: "latin_polish"},
		{Key: "bottom_title", Role: domain.RoleBottomTitle, MaxLength: 30, AllowedCharset: "latin_polish",
			AllowCustom: allowCustom, Options: []string{"Kult Ciemnej Budy", "Mosh pod stołem"}},
	}
}

func TestValidateDesignTexts_BottomTitle(t *testing.T) {
	t.Parallel()
	var policy domain.TextPolicy
	ok := func(name string, specs []domain.TextFieldSpec, title, want string) {
		t.Helper()
		out, err := domain.ValidateDesignTexts(specs, nil, map[string]string{"dog_name": "Burek", "bottom_title": title}, policy)
		if err != nil || out["bottom_title"] != want {
			t.Fatalf("%s: out=%v err=%v, want %q", name, out, err, want)
		}
	}
	ok("option other case and spacing", bottomTitleSpecs(true), "kult ciemnej  budy", "Kult Ciemnej Budy")
	ok("custom collapsed", bottomTitleSpecs(true), " Mój  pies ", "Mój pies")
	ok("option without custom", bottomTitleSpecs(false), "mosh pod stołem", "Mosh pod stołem")
	for name, tc := range map[string]struct {
		specs  []domain.TextFieldSpec
		input  map[string]string
		reason string
	}{
		"too long":      {bottomTitleSpecs(true), map[string]string{"dog_name": "Burek", "bottom_title": strings.Repeat("a", 31)}, domain.TextReasonTooLong},
		"charset":       {bottomTitleSpecs(true), map[string]string{"dog_name": "Burek", "bottom_title": "Hej!"}, domain.TextReasonCharset},
		"blocked":       {bottomTitleSpecs(true), map[string]string{"dog_name": "Burek", "bottom_title": "ty kurwa"}, domain.TextReasonBlockedWord},
		"empty":         {bottomTitleSpecs(true), map[string]string{"dog_name": "Burek", "bottom_title": ""}, domain.TextReasonMissing},
		"missing":       {bottomTitleSpecs(true), map[string]string{"dog_name": "Burek"}, domain.TextReasonMissing},
		"not an option": {bottomTitleSpecs(false), map[string]string{"dog_name": "Burek", "bottom_title": "Mój pies"}, domain.TextReasonNotAnOption},
	} {
		_, err := domain.ValidateDesignTexts(tc.specs, nil, tc.input, policy)
		assertTextErr(t, name, err, "bottom_title", tc.reason)
	}
	// Options are the owner's words: exempt from the blocked list.
	specs := bottomTitleSpecs(false)
	specs[1].Options = []string{"Ty kurwa"}
	ok("blocked word in an option", specs, "ty kurwa", "Ty kurwa")
}

func TestValidateDesignTexts_DogNameBlocked(t *testing.T) {
	t.Parallel()
	_, err := domain.ValidateDesignTexts(bottomTitleSpecs(true), nil,
		map[string]string{"dog_name": "Kurwa", "bottom_title": "Kult Ciemnej Budy"}, domain.TextPolicy{})
	assertTextErr(t, "dog_name", err, "dog_name", domain.TextReasonBlockedWord)
}

func TestDesign_Approve(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	d := domain.Design{Status: domain.DesignPreviewReady}
	if err := d.Approve("ver-1", now); err != nil {
		t.Fatal(err)
	}
	if d.Status != domain.DesignApproved || d.ApprovedVersionID != "ver-1" || !d.UpdatedAt.Equal(now) {
		t.Fatalf("%+v", d)
	}
	if !d.ExpiresAt.Equal(now.Add(domain.DesignRetentionUnordered)) {
		t.Fatalf("approve must slide expires_at: %v", d.ExpiresAt)
	}
	if err := d.Approve("ver-2", now); err == nil {
		t.Fatal("second Approve from approved must fail at domain")
	}
	for _, st := range []string{domain.DesignDraft, domain.DesignGenerating, domain.DesignGenerationFailed, domain.DesignOrdered} {
		bad := domain.Design{Status: st}
		if err := bad.Approve("ver-1", now); err == nil {
			t.Fatalf("status %s must reject Approve", st)
		}
	}
	empty := domain.Design{Status: domain.DesignPreviewReady}
	if err := empty.Approve("  ", now); err == nil {
		t.Fatal("empty version id")
	}
}

func TestDesign_MarkOrdered(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 22, 20, 0, 0, 0, time.UTC)
	d := domain.Design{Status: domain.DesignApproved, UpdatedAt: now.Add(-time.Hour), ExpiresAt: now.Add(time.Hour)}
	if err := d.MarkOrdered(now); err != nil {
		t.Fatal(err)
	}
	if d.Status != domain.DesignOrdered || !d.UpdatedAt.Equal(now) || !d.ExpiresAt.Equal(now.Add(time.Hour)) {
		t.Fatalf("%+v", d)
	}
	updated := d.UpdatedAt
	if err := d.MarkOrdered(now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if d.Status != domain.DesignOrdered || !d.UpdatedAt.Equal(updated) {
		t.Fatalf("second MarkOrdered changed %+v", d)
	}
	for _, st := range []string{domain.DesignDraft, domain.DesignPreviewReady, domain.DesignExpired} {
		bad := domain.Design{Status: st}
		if err := bad.MarkOrdered(now); err == nil {
			t.Fatalf("status %s must reject MarkOrdered", st)
		}
	}
}

func TestDesign_CloneDraft(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	src := domain.Design{
		Status: domain.DesignApproved, TemplateID: "tpl", TemplateVersion: 2,
		Texts: map[string]string{"dog_name": "Burek"}, CustomerID: "cust",
		SourceAssetID: "old-src", ApprovedVersionID: "ver-1", LatestJobID: "job-1",
		GenerationAttempts: 2,
	}
	hash := []byte("hash-32-bytes-....................")
	draft, err := src.CloneDraft("new-des", "new-src", hash, now)
	if err != nil {
		t.Fatal(err)
	}
	if draft.Status != domain.DesignDraft || draft.ID != "new-des" || draft.SourceAssetID != "new-src" {
		t.Fatalf("%+v", draft)
	}
	if draft.TemplateID != "tpl" || draft.TemplateVersion != 2 || draft.Texts["dog_name"] != "Burek" {
		t.Fatalf("%+v", draft)
	}
	if draft.ApprovedVersionID != "" || draft.LatestJobID != "" || draft.GenerationAttempts != 0 {
		t.Fatalf("cleared fields: %+v", draft)
	}
	if !draft.ExpiresAt.Equal(now.Add(domain.DesignRetentionUnordered)) {
		t.Fatalf("expires %v", draft.ExpiresAt)
	}
	draft.Texts["dog_name"] = "mutated"
	if src.Texts["dog_name"] != "Burek" {
		t.Fatal("texts must be copied")
	}
	if _, err := src.CloneDraft("x", "y", hash, now); err != nil {
		t.Fatalf("approved clone again: %v", err)
	}
	bad := domain.Design{Status: domain.DesignPreviewReady}
	if _, err := bad.CloneDraft("a", "b", hash, now); err == nil {
		t.Fatal("preview_ready clone rejected")
	}
}

func TestNewDesignVersion(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	texts := map[string]string{"dog_name": "Burek"}
	v, err := domain.NewDesignVersion(
		"ver-1", "des-1", "tpl-1", 1, texts, "art-1", "sha256:abc",
		"fake", "fake-model", "pv1", []byte(`{"k":1}`), "", now,
	)
	if err != nil {
		t.Fatal(err)
	}
	if v.ProductionStatus != domain.ProductionPending || v.ArtworkChecksum != "sha256:abc" {
		t.Fatalf("%+v", v)
	}
	texts["dog_name"] = "x"
	if v.Texts["dog_name"] != "Burek" {
		t.Fatal("texts copied")
	}
	if _, err := domain.NewDesignVersion("", "d", "t", 1, nil, "a", "c", "p", "m", "pv", nil, "", now); err == nil {
		t.Fatal("empty id")
	}
	if _, err := domain.NewDesignVersion("v", "d", "t", 0, nil, "a", "c", "p", "m", "pv", nil, "", now); err == nil {
		t.Fatal("version < 1")
	}
	if _, err := domain.NewDesignVersion("v", "d", "t", 1, nil, "a", "c", "", "m", "pv", nil, "", now); err == nil {
		t.Fatal("empty provider")
	}
}

func TestProductionStatuses_GoldenADR0006(t *testing.T) {
	t.Parallel()
	want := []string{"pending", "preparing", "ready", "failed"}
	if len(domain.ProductionStatuses) != len(want) {
		t.Fatalf("len=%d", len(domain.ProductionStatuses))
	}
	for i := range want {
		if domain.ProductionStatuses[i] != want[i] {
			t.Fatalf("[%d]=%q", i, domain.ProductionStatuses[i])
		}
	}
}

// Review fix: the Latin charsets are the letters a print font has (ASCII, Latin-1 and
// Latin Extended-A), so small capitals, hooked letters and fullwidth forms are refused
// before the blocked-words check could be fooled by them.
func TestValidateDesignTexts_CharsetRefusesLookalikes(t *testing.T) {
	t.Parallel()
	for _, charset := range []string{"latin", "latin_polish", ""} {
		spec := []domain.TextFieldSpec{{Key: "dog_name", MaxLength: 20, AllowedCharset: charset}}
		for _, s := range []string{"ꜰᴜᴄᴋ", "ƒuck", "shɩt", "ｆｕｃｋ", "ĸot", "ſhit"} {
			_, err := domain.ValidateDesignTexts(spec, nil, map[string]string{"dog_name": s}, domain.TextPolicy{})
			assertTextErr(t, charset+" "+s, err, "dog_name", domain.TextReasonCharset)
		}
		for _, s := range []string{"León", "Zoë", "Müller", "Ångström", "Đorđe", "Işık", "Œuvre"} {
			if _, err := domain.ValidateDesignTexts(spec, nil, map[string]string{"dog_name": s}, domain.TextPolicy{}); err != nil {
				t.Fatalf("%s %q: %v", charset, s, err)
			}
		}
	}
}

// Review fix: a key the client invented is not echoed back as the error's field.
func TestValidateDesignTexts_UnknownKeyHasNoField(t *testing.T) {
	t.Parallel()
	spec := []domain.TextFieldSpec{{Key: "dog_name", MaxLength: 12, AllowedCharset: "latin_polish"}}
	_, err := domain.ValidateDesignTexts(spec, nil, map[string]string{"dog_name": "Burek", "kurwa": "x"}, domain.TextPolicy{})
	assertTextErr(t, "unknown key", err, "", domain.TextReasonUnknownKey)
}

func TestValidateTextCharset_RefusesMiddleDotL(t *testing.T) {
	t.Parallel()
	for _, cs := range []string{"latin", "latin_polish", ""} {
		for _, s := range []string{"Pa\u0140la", "PA\u013FLA"} {
			if domain.ValidateTextCharset(s, cs) == nil {
				t.Errorf("charset %q accepted %q", cs, s)
			}
		}
	}
}

// The body has no field; the log message keeps a short quoted copy for debugging.
func TestValidateDesignTexts_UnknownKeyMessageQuotesKey(t *testing.T) {
	t.Parallel()
	spec := []domain.TextFieldSpec{{Key: "dog_name", MaxLength: 12, AllowedCharset: "latin_polish"}}
	long := "dog_nmae" + strings.Repeat("x", 60)
	_, err := domain.ValidateDesignTexts(spec, nil, map[string]string{"dog_name": "Burek", long: "x"}, domain.TextPolicy{})
	var te *domain.ErrInvalidTexts
	if !errors.As(err, &te) || te.Field != "" || !strings.Contains(te.Message, `"dog_nmae`) || strings.Contains(te.Message, long) {
		t.Fatalf("err = %#v, want message with a shortened quoted key", err)
	}
}
