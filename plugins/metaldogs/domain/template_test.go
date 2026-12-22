package domain_test

import (
	"strings"
	"testing"

	"github.com/akarso/shopanda/plugins/metaldogs/domain"
	"github.com/akarso/shopanda/plugins/metaldogs/generation"
)

func validTemplate() domain.Template {
	return domain.Template{
		Slug:          "head-front-blackmetal",
		Title:         map[string]string{"pl": "Test"},
		Genre:         "black_metal",
		StyleCategory: "head_portrait",
		PromptInstructions: domain.PromptInstructions{
			Text:          "prompt",
			PromptVersion: "g2-v1",
		},
		ModelParameters: domain.ModelParameters{
			Model: "gpt-image-2.5-sunburst", Width: 1024, Height: 1024, Seed: 1,
		},
		PhotoRequirements: domain.PhotoRequirements{
			Pose: "head_front",
		},
		TextFields: domain.TextFields{
			Editable: []domain.EditableText{{
				Key: "dog_name", MaxLength: 12, AllowedCharset: "latin_polish",
			}},
			Fixed: []domain.FixedText{},
		},
		OutputConfig: domain.OutputConfig{
			CanvasWidth: 1024, CanvasHeight: 1024, Monochrome: true,
			PrintArea: domain.PrintArea{X: 0, Y: 0, Width: 1024, Height: 1024},
		},
	}
}

func TestTemplate_Validate_Table(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		mutate  func(*domain.Template)
		wantErr string
	}{
		{name: "ok", mutate: func(*domain.Template) {}},
		{name: "bad slug", mutate: func(t *domain.Template) { t.Slug = "Bad Slug" }, wantErr: "invalid slug"},
		{name: "missing pose", mutate: func(t *domain.Template) { t.PhotoRequirements.Pose = "" }, wantErr: "unknown photo pose"},
		{name: "partial WxH", mutate: func(t *domain.Template) { t.ModelParameters.Height = 0 }, wantErr: "both be set"},
		{name: "model canvas mismatch", mutate: func(t *domain.Template) {
			t.ModelParameters.Width, t.ModelParameters.Height = 512, 512
		}, wantErr: "must match output_config canvas"},
		{name: "missing model", mutate: func(t *domain.Template) { t.ModelParameters.Model = "" }, wantErr: "model required"},
		{name: "bad charset", mutate: func(tpl *domain.Template) {
			tpl.TextFields.Editable[0].AllowedCharset = "emoji"
		}, wantErr: "allowed_charset"},
		{name: "no dog_name", mutate: func(tpl *domain.Template) {
			tpl.TextFields.Editable[0].Key = "band_name"
		}, wantErr: "dog_name"},
		{name: "dup dog_name", mutate: func(tpl *domain.Template) {
			tpl.TextFields.Editable = append(tpl.TextFields.Editable, domain.EditableText{
				Key: "dog_name", MaxLength: 8, AllowedCharset: "latin_polish",
			})
		}, wantErr: "duplicate editable"},
		{name: "print OOB", mutate: func(tpl *domain.Template) {
			tpl.OutputConfig.PrintArea.Width = 2000
		}, wantErr: "print_area outside"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tpl := validTemplate()
			tc.mutate(&tpl)
			err := tpl.Validate()
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("Validate: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want containing %q", err, tc.wantErr)
			}
		})
	}
}

func TestTemplate_ContentHash_StableAndSensitive(t *testing.T) {
	t.Parallel()
	a := validTemplate()
	b := validTemplate()
	ha, err := a.ContentHashDigest()
	if err != nil {
		t.Fatal(err)
	}
	hb, err := b.ContentHashDigest()
	if err != nil {
		t.Fatal(err)
	}
	if ha != hb {
		t.Fatalf("identical defs differ: %s vs %s", ha, hb)
	}
	b.PromptInstructions.Text = "changed"
	hc, err := b.ContentHashDigest()
	if err != nil {
		t.Fatal(err)
	}
	if hc == ha {
		t.Fatal("prompt edit must change hash")
	}
}

func TestTemplate_NormalizeTextKeys_DogName(t *testing.T) {
	t.Parallel()
	tpl := validTemplate()
	tpl.TextFields.Editable[0].Key = " dog_name "
	tpl.NormalizeTextKeys()
	if err := tpl.Validate(); err != nil {
		t.Fatal(err)
	}
	if tpl.TextFields.Editable[0].Key != "dog_name" {
		t.Fatalf("key = %q", tpl.TextFields.Editable[0].Key)
	}
}

func TestTemplate_Validate_RejectsUnnormalizedKey(t *testing.T) {
	t.Parallel()
	tpl := validTemplate()
	tpl.TextFields.Editable[0].Key = " dog_name "
	if err := tpl.Validate(); err == nil {
		t.Fatal("expected whitespace key rejected without NormalizeTextKeys")
	}
}

func TestMaxCanvasDimension_MatchesGeneration(t *testing.T) {
	t.Parallel()
	if domain.MaxCanvasDimension != generation.MaxDimension {
		t.Fatalf("MaxCanvasDimension=%d generation.MaxDimension=%d", domain.MaxCanvasDimension, generation.MaxDimension)
	}
}

func TestTemplate_Validate_AllowsOmittedModelSize(t *testing.T) {
	t.Parallel()
	tpl := validTemplate()
	tpl.ModelParameters.Width, tpl.ModelParameters.Height = 0, 0
	if err := tpl.Validate(); err != nil {
		t.Fatal(err)
	}
	w, h, _ := tpl.GenerationWidthHeight()
	if w != 1024 || h != 1024 {
		t.Fatalf("GenerationWidthHeight = %dx%d, want canvas 1024x1024", w, h)
	}
}

func TestFileDefinition_OmitsMonochromeDefaultsTrue(t *testing.T) {
	t.Parallel()
	def := domain.FileDefinition{
		Slug:          "head-front-test",
		Title:         map[string]string{"pl": "Test"},
		Genre:         "g",
		StyleCategory: "s",
		PromptInstructions: domain.PromptInstructions{
			Text: "p", PromptVersion: "v",
		},
		ModelParameters:   domain.ModelParameters{Model: "m", Width: 64, Height: 64},
		PhotoRequirements: domain.PhotoRequirements{Pose: "head_front"},
		TextFields: domain.TextFields{
			Editable: []domain.EditableText{{Key: "dog_name", MaxLength: 8, AllowedCharset: "latin_polish"}},
		},
		OutputConfig: domain.FileOutputConfig{
			CanvasWidth: 64, CanvasHeight: 64,
			PrintArea: domain.PrintArea{Width: 64, Height: 64},
		},
	}
	tpl := def.ToTemplate()
	if !tpl.OutputConfig.Monochrome {
		t.Fatal("omitted monochrome must default true")
	}
	if err := tpl.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestTemplate_ContentHash_NilFixedEqualsEmpty(t *testing.T) {
	t.Parallel()
	a := validTemplate()
	a.TextFields.Fixed = nil
	b := validTemplate()
	b.TextFields.Fixed = []domain.FixedText{}
	ha, err := a.ContentHashDigest()
	if err != nil {
		t.Fatal(err)
	}
	hb, err := b.ContentHashDigest()
	if err != nil {
		t.Fatal(err)
	}
	if ha != hb {
		t.Fatalf("nil vs empty fixed must hash equal: %s vs %s", ha, hb)
	}
}

func TestTemplate_Validate_Title(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		title   map[string]string
		wantErr string
	}{
		{name: "missing pl", title: map[string]string{"en": "Front"}, wantErr: "title.pl required"},
		{name: "nil", title: nil, wantErr: "title.pl required"},
		{name: "blank pl", title: map[string]string{"pl": "   "}, wantErr: "title.pl required"},
		{name: "pl too long", title: map[string]string{"pl": strings.Repeat("ą", 61)}, wantErr: "title.pl"},
		{name: "pl at limit", title: map[string]string{"pl": strings.Repeat("ą", 60)}},
		{name: "upper key", title: map[string]string{"pl": "Portret", "PL": "x"}, wantErr: "title language"},
		{name: "long key", title: map[string]string{"pl": "Portret", "pol1": "x"}, wantErr: "title language"},
		{name: "empty en", title: map[string]string{"pl": "Portret", "en": ""}, wantErr: "title.en"},
		{name: "pl and en", title: map[string]string{"pl": "Portret z przodu", "en": "Front portrait"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tpl := validTemplate()
			tpl.Title = tc.title
			err := tpl.Validate()
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("Validate() = %v, want nil", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Validate() = %v, want error containing %q", err, tc.wantErr)
			}
		})
	}
}

func TestTemplate_ContentHash_TitleChanges(t *testing.T) {
	t.Parallel()
	a, b, a2 := validTemplate(), validTemplate(), validTemplate()
	a.Title = map[string]string{"pl": "A"}
	b.Title = map[string]string{"pl": "B"}
	a2.Title = map[string]string{"pl": "A"}
	ha, err := a.ContentHashDigest()
	if err != nil {
		t.Fatal(err)
	}
	hb, _ := b.ContentHashDigest()
	ha2, _ := a2.ContentHashDigest()
	if ha == hb {
		t.Fatal("different titles hash equal")
	}
	if ha != ha2 {
		t.Fatal("same title hashes differ")
	}
}

func TestFileDefinition_ToTemplate_TrimsTitle(t *testing.T) {
	t.Parallel()
	got := domain.FileDefinition{Title: map[string]string{" pl ": "  Portret  "}}.ToTemplate()
	if got.Title["pl"] != "Portret" {
		t.Fatalf("Title = %#v, want pl=Portret", got.Title)
	}
}
