package postgres_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/akarso/shopanda/plugins/metaldogs/adapters/postgres"
	"github.com/akarso/shopanda/plugins/metaldogs/application"
	"github.com/akarso/shopanda/plugins/metaldogs/domain"
	"github.com/akarso/shopanda/plugins/metaldogs/ports"
	"github.com/akarso/shopanda/plugins/metaldogs/testutil"
)

func TestTemplateStore_LoadDraft_RoundTripAndVersionBump(t *testing.T) {
	db := testutil.OpenIsolated(t, "templates_store")
	store := postgres.NewTemplateStore(db)
	cat := &application.TemplateCatalog{Store: store, IDs: ports.UUIDGenerator{}}
	ctx := context.Background()

	dir := t.TempDir()
	path := filepath.Join(dir, "head-front-blackmetal.yaml")
	body := minimalYAML("head-front-blackmetal", "prompt-a")
	if err := os.WriteFile(path, []byte(body), 0o640); err != nil {
		t.Fatal(err)
	}

	r1, err := cat.LoadDraft(ctx, path)
	if err != nil || !r1.Created || r1.Template.Version != 1 || r1.Template.Status != domain.TemplateDraft {
		t.Fatalf("first load: %+v err=%v", r1, err)
	}
	r2, err := cat.LoadDraft(ctx, path)
	if err != nil || r2.Created || r2.Template.Version != 1 {
		t.Fatalf("noop reload: %+v err=%v", r2, err)
	}

	if err := os.WriteFile(path, []byte(minimalYAML("head-front-blackmetal", "prompt-b")), 0o640); err != nil {
		t.Fatal(err)
	}
	r3, err := cat.LoadDraft(ctx, path)
	if err != nil || !r3.Created || r3.Template.Version != 2 {
		t.Fatalf("version bump: %+v err=%v", r3, err)
	}

	got, ok, err := store.GetBySlugVersion(ctx, "head-front-blackmetal", 2)
	if err != nil || !ok || got.PromptInstructions.White != "prompt-b" {
		t.Fatalf("get v2: %+v ok=%v err=%v", got, ok, err)
	}

	pub, err := cat.Publish(ctx, "head-front-blackmetal", 0)
	if err != nil || pub.Status != domain.TemplatePublished || pub.Version != 2 {
		t.Fatalf("publish: %+v err=%v", pub, err)
	}
	if pub.PublishedAt == nil {
		t.Fatal("PublishedAt must be set after publish")
	}
	// Older draft is retired on publish so default publish cannot revive it.
	v1, ok, err := store.GetBySlugVersion(ctx, "head-front-blackmetal", 1)
	if err != nil || !ok || v1.Status != domain.TemplateRetired {
		t.Fatalf("v1 status after publish: %+v", v1)
	}

	retired, err := cat.Retire(ctx, "head-front-blackmetal")
	if err != nil || retired.Status != domain.TemplateRetired {
		t.Fatalf("retire: %+v err=%v", retired, err)
	}

	// Unchanged YAML after retire must create a new draft (not no-op on retired hash).
	r4, err := cat.LoadDraft(ctx, path)
	if err != nil || !r4.Created || r4.Template.Version != 3 || r4.Template.Status != domain.TemplateDraft {
		t.Fatalf("load after retire: %+v err=%v", r4, err)
	}
	pub2, err := cat.Publish(ctx, "head-front-blackmetal", 0)
	if err != nil || pub2.Version != 3 || pub2.Status != domain.TemplatePublished {
		t.Fatalf("republish after load: %+v err=%v", pub2, err)
	}
}

func TestTemplateStore_UniquePublishedIndex(t *testing.T) {
	db := testutil.OpenIsolated(t, "templates_unique_pub")
	store := postgres.NewTemplateStore(db)
	ids := ports.UUIDGenerator{}
	ctx := context.Background()

	mk := func(version int) domain.Template {
		t := domain.Template{
			ID: ids.New(), Slug: "uniq-pub", Status: domain.TemplateDraft, Version: version,
			Genre: "g", StyleCategory: "s", ContentHash: fmt.Sprintf("hash-%d", version),
			PromptInstructions: domain.PromptInstructions{Text: "p", PromptVersion: "v"},
			ModelParameters:    domain.ModelParameters{Model: "gpt-image-2.5-sunburst"},
			PhotoRequirements:  domain.PhotoRequirements{Pose: "head_front"},
			TextFields: domain.TextFields{
				Editable: []domain.EditableText{{Key: "dog_name", MaxLength: 8, AllowedCharset: "latin_polish"}},
				Fixed:    []domain.FixedText{},
			},
			OutputConfig: domain.OutputConfig{
				CanvasWidth: 64, CanvasHeight: 64, Monochrome: true,
				PrintArea: domain.PrintArea{Width: 64, Height: 64},
			},
		}
		return t
	}
	a := mk(1)
	b := mk(2)
	if err := store.InsertDraft(ctx, a); err != nil {
		t.Fatal(err)
	}
	if err := store.InsertDraft(ctx, b); err != nil {
		t.Fatal(err)
	}
	if err := store.SetStatus(ctx, a.ID, domain.TemplatePublished); err != nil {
		t.Fatal(err)
	}
	err := store.SetStatus(ctx, b.ID, domain.TemplatePublished)
	if err == nil {
		t.Fatal("expected unique published-per-slug violation")
	}
	if !strings.Contains(err.Error(), "metaldogs_templates_one_published_per_slug") &&
		!strings.Contains(err.Error(), "unique") &&
		!strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestTemplateStore_ListPublished_AndGetByID(t *testing.T) {
	db := testutil.OpenIsolated(t, "templates_list_pub")
	store := postgres.NewTemplateStore(db)
	cat := &application.TemplateCatalog{Store: store, IDs: ports.UUIDGenerator{}}
	ctx := context.Background()
	dir := t.TempDir()

	write := func(slug, genre, prompt string) string {
		t.Helper()
		path := filepath.Join(dir, slug+".yaml")
		body := strings.ReplaceAll(minimalYAML(slug, prompt), "genre: black_metal", "genre: "+genre)
		if err := os.WriteFile(path, []byte(body), 0o640); err != nil {
			t.Fatal(err)
		}
		return path
	}

	pathA := write("tpl-a", "black_metal", "a")
	pathB := write("tpl-b", "punk", "b")
	pathDraft := write("tpl-draft", "punk", "draft-only")
	if _, err := cat.LoadDraft(ctx, pathA); err != nil {
		t.Fatal(err)
	}
	if _, err := cat.LoadDraft(ctx, pathB); err != nil {
		t.Fatal(err)
	}
	if _, err := cat.LoadDraft(ctx, pathDraft); err != nil {
		t.Fatal(err)
	}
	pubA, err := cat.Publish(ctx, "tpl-a", 0)
	if err != nil {
		t.Fatal(err)
	}
	pubB, err := cat.Publish(ctx, "tpl-b", 0)
	if err != nil {
		t.Fatal(err)
	}

	all, err := store.ListPublished(ctx, "")
	if err != nil || len(all) != 2 {
		t.Fatalf("all=%v err=%v", all, err)
	}
	if all[0].Slug != "tpl-a" || all[1].Slug != "tpl-b" {
		t.Fatalf("order = %s,%s", all[0].Slug, all[1].Slug)
	}
	punk, err := store.ListPublished(ctx, "punk")
	if err != nil || len(punk) != 1 || punk[0].ID != pubB.ID {
		t.Fatalf("punk=%v err=%v", punk, err)
	}
	none, err := store.ListPublished(ctx, "nope")
	if err != nil || len(none) != 0 {
		t.Fatalf("unknown genre = %v err=%v", none, err)
	}

	got, ok, err := store.GetPublishedByID(ctx, pubA.ID)
	if err != nil || !ok || got.Slug != "tpl-a" {
		t.Fatalf("get published: %+v ok=%v err=%v", got, ok, err)
	}
	// Projection must not require (or expose) prompt/model — empty on public view.
	if got.PhotoRequirements.Pose != "head_front" {
		t.Fatalf("public projection incomplete: %+v", got)
	}
	draft, ok, err := store.LatestDraftBySlug(ctx, "tpl-draft")
	if err != nil || !ok {
		t.Fatal(err)
	}
	if _, ok, err := store.GetPublishedByID(ctx, draft.ID); err != nil || ok {
		t.Fatalf("draft must not be gettable as published, ok=%v err=%v", ok, err)
	}

	retired, err := cat.Retire(ctx, "tpl-a")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, err := store.GetPublishedByID(ctx, retired.ID); err != nil || ok {
		t.Fatalf("retired must not be gettable as published, ok=%v err=%v", ok, err)
	}
	afterRetire, err := store.ListPublished(ctx, "")
	if err != nil || len(afterRetire) != 1 || afterRetire[0].ID != pubB.ID {
		t.Fatalf("list after retire = %+v err=%v", afterRetire, err)
	}
}

func minimalYAML(slug, prompt string) string {
	return `slug: ` + slug + `
title: { pl: "Test" }
genre: black_metal
style_category: head_portrait
prompt_instructions:
  white: ` + prompt + `
  black: b
  prompt_version: g2-test
model_parameters:
  model: gpt-image-2.5-sunburst
  width: 1024
  height: 1024
  seed: 1
photo_requirements:
  pose: head_front
text_fields:
  editable:
    - key: dog_name
      role: top_name
      max_length: 12
      allowed_charset: latin_polish
    - key: bottom_title
      role: bottom_title
      max_length: 30
      allowed_charset: latin_polish
      allow_custom: true
      options: ["Kult"]
  fixed: []
output_config:
  canvas_width: 1024
  canvas_height: 1024
  monochrome: true
  print_area: { x: 0, y: 0, width: 1024, height: 1024 }
`
}

func loadTitledDraft(t *testing.T, cat *application.TemplateCatalog, slug string) {
	t.Helper()
	body := strings.Replace(minimalYAML(slug, "prompt"), `title: { pl: "Test" }`, `title: { pl: "Portret z przodu", en: "Front portrait" }`, 1)
	path := filepath.Join(t.TempDir(), slug+".yaml")
	if err := os.WriteFile(path, []byte(body), 0o640); err != nil {
		t.Fatal(err)
	}
	if _, err := cat.LoadDraft(context.Background(), path); err != nil {
		t.Fatal(err)
	}
}

func TestTemplateStore_TitleRoundTrip(t *testing.T) {
	db := testutil.OpenIsolated(t, "templates_title")
	store := postgres.NewTemplateStore(db)
	cat := &application.TemplateCatalog{Store: store, IDs: ports.UUIDGenerator{}}
	loadTitledDraft(t, cat, "tpl-title")
	got, ok, err := store.GetBySlugVersion(context.Background(), "tpl-title", 1)
	if err != nil || !ok {
		t.Fatalf("get: ok=%v err=%v", ok, err)
	}
	if got.Title["pl"] != "Portret z przodu" || got.Title["en"] != "Front portrait" || len(got.Title) != 2 {
		t.Fatalf("Title = %#v", got.Title)
	}
}

func TestTemplateStore_PublishedTitle(t *testing.T) {
	db := testutil.OpenIsolated(t, "templates_pub_title")
	store := postgres.NewTemplateStore(db)
	cat := &application.TemplateCatalog{Store: store, IDs: ports.UUIDGenerator{}}
	ctx := context.Background()
	loadTitledDraft(t, cat, "tpl-title")
	pub, err := cat.Publish(ctx, "tpl-title", 0)
	if err != nil {
		t.Fatal(err)
	}
	all, err := store.ListPublished(ctx, "")
	if err != nil || len(all) != 1 || all[0].Title["pl"] != "Portret z przodu" {
		t.Fatalf("list = %+v err=%v", all, err)
	}
	one, ok, err := store.GetPublishedByID(ctx, pub.ID)
	if err != nil || !ok || one.Title["pl"] != "Portret z przodu" {
		t.Fatalf("get = %+v ok=%v err=%v", one, ok, err)
	}
}

func TestTemplateStore_RoundTrip_TextsAndInks(t *testing.T) {
	db := testutil.OpenIsolated(t, "templates_inks")
	store := postgres.NewTemplateStore(db)
	ctx := context.Background()
	tpl := domain.Template{
		ID: ports.UUIDGenerator{}.New(), Slug: "inks", Status: domain.TemplateDraft, Version: 1,
		Genre: "g", StyleCategory: "s", ContentHash: "h",
		PromptInstructions: domain.PromptInstructions{White: "W", Black: "B", PromptVersion: "g2b-v1"},
		ModelParameters:    domain.ModelParameters{Model: "gpt-image-2.5-sunburst"},
		PhotoRequirements:  domain.PhotoRequirements{Pose: "head_front"},
		TextFields: domain.TextFields{
			Editable: []domain.EditableText{
				{Key: "dog_name", Role: domain.RoleTopName, MaxLength: 12, AllowedCharset: "latin_polish", Options: []string{}},
				{Key: "bottom_title", Role: domain.RoleBottomTitle, MaxLength: 30, AllowedCharset: "latin_polish",
					AllowCustom: true, Options: []string{"Kult Ciemnej Budy", "Mosh pod stołem"}},
			},
			Fixed: []domain.FixedText{},
		},
		OutputConfig: domain.OutputConfig{CanvasWidth: 64, CanvasHeight: 64, Monochrome: true,
			PrintArea: domain.PrintArea{Width: 64, Height: 64}},
	}
	if err := store.InsertDraft(ctx, tpl); err != nil {
		t.Fatal(err)
	}
	got, ok, err := store.GetBySlugVersion(ctx, "inks", 1)
	if err != nil || !ok {
		t.Fatalf("get: ok=%v err=%v", ok, err)
	}
	if got.PromptInstructions != tpl.PromptInstructions {
		t.Fatalf("prompts = %+v", got.PromptInstructions)
	}
	if !reflect.DeepEqual(got.TextFields.Editable, tpl.TextFields.Editable) {
		t.Fatalf("editable = %#v", got.TextFields.Editable)
	}
	// Public reads offer a white tee only with a black prompt, without loading prompts (C8).
	if pub, _, err := store.GetPublicByID(ctx, tpl.ID); err != nil || !reflect.DeepEqual(pub.TeeColours, []string{"black", "white"}) {
		t.Fatalf("g2b tee colours = %v err=%v", pub.TeeColours, err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE metaldogs_templates SET prompt_instructions = '{"white":"W","black":"  ","prompt_version":"v"}'::jsonb WHERE id = $1`, tpl.ID); err != nil {
		t.Fatal(err)
	}
	if pub, _, err := store.GetPublicByID(ctx, tpl.ID); err != nil || !reflect.DeepEqual(pub.TeeColours, []string{"black"}) {
		t.Fatalf("blank black prompt tee colours = %v err=%v", pub.TeeColours, err)
	}
	// Same rule as the worker (strings.TrimSpace): newlines, tabs and Unicode spaces
	// are blank too, so the white tee is not offered (C8 review).
	for _, blank := range []string{"\n", "\t\r\n", "\u00a0", "\u3000 \u2028"} {
		raw, err := json.Marshal(map[string]string{"white": "W", "black": blank, "prompt_version": "v"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, `UPDATE metaldogs_templates SET prompt_instructions = $2::jsonb WHERE id = $1`, tpl.ID, string(raw)); err != nil {
			t.Fatal(err)
		}
		if pub, _, err := store.GetPublicByID(ctx, tpl.ID); err != nil || !reflect.DeepEqual(pub.TeeColours, []string{"black"}) {
			t.Fatalf("black prompt %q: tee colours = %v err=%v", blank, pub.TeeColours, err)
		}
	}
	// A row written before G2b keeps generating: its single prompt reads as white.
	if _, err := db.ExecContext(ctx, `UPDATE metaldogs_templates SET prompt_instructions = '{"text":"L","prompt_version":"v"}'::jsonb WHERE id = $1`, tpl.ID); err != nil {
		t.Fatal(err)
	}
	legacy, _, err := store.GetBySlugVersion(ctx, "inks", 1)
	if err != nil {
		t.Fatal(err)
	}
	if w, err := legacy.PromptInstructions.ForInk(domain.InkWhite); err != nil || w != "L" {
		t.Fatalf("legacy white = %q err=%v", w, err)
	}
	if pub, _, err := store.GetPublicByID(ctx, tpl.ID); err != nil || !reflect.DeepEqual(pub.TeeColours, []string{"black"}) {
		t.Fatalf("legacy tee colours = %v err=%v", pub.TeeColours, err)
	}
}
