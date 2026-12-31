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
			White:         "white prompt",
			Black:         "black prompt",
			PromptVersion: "g2b-v1",
		},
		ModelParameters: domain.ModelParameters{
			Model: "gpt-image-2.5-sunburst", Width: 1024, Height: 1024, Seed: 1,
		},
		PhotoRequirements: domain.PhotoRequirements{
			Pose: "head_front",
		},
		TextFields: domain.TextFields{
			Editable: []domain.EditableText{
				{Key: "dog_name", Role: domain.RoleTopName, MaxLength: 12, AllowedCharset: "latin_polish"},
				bottomTitleField(),
			},
			Fixed: []domain.FixedText{},
		},
		OutputConfig: domain.OutputConfig{
			CanvasWidth: 1024, CanvasHeight: 1024, Monochrome: true,
			PrintArea: domain.PrintArea{X: 0, Y: 0, Width: 1024, Height: 1024},
		},
	}
}

func bottomTitleField() domain.EditableText {
	return domain.EditableText{
		Key: "bottom_title", Role: domain.RoleBottomTitle, MaxLength: 30, AllowedCharset: "latin_polish",
		AllowCustom: true, Options: []string{"Kult Ciemnej Budy", "Szczekam w ciemności"},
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
		{name: "dog_name max_length 40", mutate: func(t *domain.Template) { t.TextFields.Editable[0].MaxLength = 40 }},
		{name: "dog_name max_length 41", mutate: func(t *domain.Template) { t.TextFields.Editable[0].MaxLength = 41 }, wantErr: "top_name max_length must be 1-40"},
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
	b.PromptInstructions.White = "changed"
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
			White: "w", Black: "b", PromptVersion: "v",
		},
		ModelParameters:   domain.ModelParameters{Model: "m", Width: 64, Height: 64},
		PhotoRequirements: domain.PhotoRequirements{Pose: "head_front"},
		TextFields: domain.TextFields{
			Editable: []domain.EditableText{
				{Key: "dog_name", Role: domain.RoleTopName, MaxLength: 8, AllowedCharset: "latin_polish"},
				{Key: "bottom_title", Role: domain.RoleBottomTitle, AllowedCharset: "latin_polish", AllowCustom: true},
			},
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

func TestTemplate_Validate_PerInkPrompts(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		mutate  func(*domain.PromptInstructions)
		wantErr string
	}{
		{"missing white", func(p *domain.PromptInstructions) { p.White = "  " }, "prompt_instructions.white required"},
		{"missing black", func(p *domain.PromptInstructions) { p.Black = "" }, "prompt_instructions.black required"},
		{"legacy text", func(p *domain.PromptInstructions) { p.Text = "old" }, "prompt_instructions.text is the old format"},
		{"missing version", func(p *domain.PromptInstructions) { p.PromptVersion = "" }, "prompt_version required"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tpl := validTemplate()
			tc.mutate(&tpl.PromptInstructions)
			if err := tpl.Validate(); err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want %q", err, tc.wantErr)
			}
		})
	}
}

func TestTemplate_Validate_TextRoles(t *testing.T) {
	t.Parallel()
	bottom := func(tpl *domain.Template) *domain.EditableText { return &tpl.TextFields.Editable[1] }
	for _, tc := range []struct {
		name    string
		mutate  func(*domain.Template)
		wantErr string
	}{
		{"missing role", func(tpl *domain.Template) { tpl.TextFields.Editable[0].Role = "" }, "editable \"dog_name\" role required"},
		{"unknown role", func(tpl *domain.Template) { bottom(tpl).Role = "subtitle" }, "unknown role \"subtitle\""},
		{"two top_name", func(tpl *domain.Template) {
			tpl.TextFields.Editable = append(tpl.TextFields.Editable, domain.EditableText{Key: "band", Role: domain.RoleTopName, MaxLength: 5, AllowedCharset: "latin"})
		}, "exactly one top_name"},
		{"no bottom_title", func(tpl *domain.Template) { tpl.TextFields.Editable = tpl.TextFields.Editable[:1] }, "exactly one bottom_title"},
		{"top_name key", func(tpl *domain.Template) { tpl.TextFields.Editable[0].Key = "band_name" }, "top_name field key must be dog_name"},
		{"bottom_title key", func(tpl *domain.Template) { bottom(tpl).Key = "tagline" }, "bottom_title field key must be bottom_title"},
		{"top_name options", func(tpl *domain.Template) { tpl.TextFields.Editable[0].Options = []string{"Rex"} }, "top_name takes no options"},
		{"top_name allow_custom", func(tpl *domain.Template) { tpl.TextFields.Editable[0].AllowCustom = true }, "top_name takes no allow_custom"},
		{"max_length 41", func(tpl *domain.Template) { bottom(tpl).MaxLength = 41 }, "bottom_title max_length must be 1-40"},
		{"no custom no options", func(tpl *domain.Template) { b := bottom(tpl); b.AllowCustom = false; b.Options = nil }, "needs at least one option when allow_custom is false"},
		{"13 options", func(tpl *domain.Template) {
			b := bottom(tpl)
			b.Options = nil
			for i := 0; i < 13; i++ {
				b.Options = append(b.Options, "Tytul "+string(rune('A'+i)))
			}
		}, "at most 12 options"},
		{"empty option", func(tpl *domain.Template) { bottom(tpl).Options = []string{"Kult", ""} }, "option 2 is empty"},
		{"untrimmed option", func(tpl *domain.Template) { bottom(tpl).Options = []string{"Kult "} }, "option 1 has surrounding whitespace"},
		{"long option", func(tpl *domain.Template) { bottom(tpl).Options = []string{strings.Repeat("ą", 31)} }, "option 1 longer than 30 characters"},
		{"charset option", func(tpl *domain.Template) { bottom(tpl).Options = []string{"Hej!"} }, "option 1: charset"},
		{"duplicate option", func(tpl *domain.Template) { bottom(tpl).Options = []string{"Kult", "Kult"} }, "duplicate option \"Kult\""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tpl := validTemplate()
			tc.mutate(&tpl)
			if err := tpl.Validate(); err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want %q", err, tc.wantErr)
			}
		})
	}
	// allow_custom false with options is fine.
	tpl := validTemplate()
	tpl.TextFields.Editable[1].AllowCustom = false
	if err := tpl.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestFileDefinition_ToTemplate_BottomTitleDefaults(t *testing.T) {
	t.Parallel()
	def := domain.FileDefinition{TextFields: domain.TextFields{Editable: []domain.EditableText{
		{Key: "bottom_title", Role: " bottom_title ", Options: []string{" Kult ", "Szczek"}},
	}}}
	got := def.ToTemplate().TextFields.Editable[0]
	if got.MaxLength != domain.DefaultBottomTitleMaxLength {
		t.Fatalf("MaxLength = %d, want 30", got.MaxLength)
	}
	if got.Role != domain.RoleBottomTitle || got.Options[0] != "Kult" {
		t.Fatalf("got %#v", got)
	}
	// Trimming happens before uniqueness: "Kult" and " Kult " collide.
	tpl := validTemplate()
	tpl.TextFields.Editable[1].Options = []string{"Kult", " Kult "}
	tpl = domain.FileDefinition{
		Slug: tpl.Slug, Title: tpl.Title, Genre: tpl.Genre, StyleCategory: tpl.StyleCategory,
		PromptInstructions: tpl.PromptInstructions, ModelParameters: tpl.ModelParameters,
		PhotoRequirements: tpl.PhotoRequirements, TextFields: tpl.TextFields,
		OutputConfig: domain.FileOutputConfig{CanvasWidth: 1024, CanvasHeight: 1024, PrintArea: tpl.OutputConfig.PrintArea},
	}.ToTemplate()
	if err := tpl.Validate(); err == nil || !strings.Contains(err.Error(), "duplicate option") {
		t.Fatalf("err = %v, want duplicate option", err)
	}
}

func TestTemplate_ContentHash_TextsAndInks(t *testing.T) {
	t.Parallel()
	hash := func(tpl domain.Template) string {
		h, err := tpl.ContentHashDigest()
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	base := hash(validTemplate())
	for name, mutate := range map[string]func(*domain.Template){
		"black prompt": func(tpl *domain.Template) { tpl.PromptInstructions.Black = "other" },
		"option text":  func(tpl *domain.Template) { tpl.TextFields.Editable[1].Options[0] = "Inny" },
		"option order": func(tpl *domain.Template) { o := tpl.TextFields.Editable[1].Options; o[0], o[1] = o[1], o[0] },
		"allow_custom": func(tpl *domain.Template) { tpl.TextFields.Editable[1].AllowCustom = false },
		"role":         func(tpl *domain.Template) { tpl.TextFields.Editable[1].Role = "x" },
	} {
		tpl := validTemplate()
		mutate(&tpl)
		if hash(tpl) == base {
			t.Fatalf("%s must change the hash", name)
		}
	}
	a, b := validTemplate(), validTemplate()
	a.TextFields.Editable[0].Options = nil
	b.TextFields.Editable[0].Options = []string{}
	if hash(a) != hash(b) {
		t.Fatal("nil vs empty options must hash equal")
	}
}

func TestPromptInstructions_ForInk(t *testing.T) {
	t.Parallel()
	p := domain.PromptInstructions{White: " W ", Black: "B"}
	if got, err := p.ForInk(domain.InkWhite); err != nil || got != "W" {
		t.Fatalf("white = %q, %v", got, err)
	}
	if got, err := p.ForInk(domain.InkBlack); err != nil || got != "B" {
		t.Fatalf("black = %q, %v", got, err)
	}
	legacy := domain.PromptInstructions{Text: "L"}
	if got, err := legacy.ForInk("white"); err != nil || got != "L" {
		t.Fatalf("legacy white = %q, %v", got, err)
	}
	if _, err := legacy.ForInk("black"); err == nil {
		t.Fatal("legacy row has no black prompt")
	}
	if _, err := p.ForInk("red"); err == nil {
		t.Fatal("unknown ink must error")
	}
}
