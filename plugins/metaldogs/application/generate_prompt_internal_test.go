package application

import (
	"testing"

	"github.com/akarso/shopanda/plugins/metaldogs/domain"
)

// C8 picks the ink from the design; until then generation uses the white prompt.
func TestBuildGenerationRequest_UsesWhitePrompt(t *testing.T) {
	t.Parallel()
	base := domain.Template{
		ModelParameters: domain.ModelParameters{Model: "fake", Width: 64, Height: 64, Seed: 1},
		OutputConfig:    domain.OutputConfig{CanvasWidth: 64, CanvasHeight: 64},
	}
	d := domain.Design{Texts: map[string]string{"dog_name": "Burek"}}
	for name, tc := range map[string]struct {
		pi   domain.PromptInstructions
		want string
	}{
		"per ink":    {domain.PromptInstructions{White: " W ", Black: "B", PromptVersion: "g2b-v1"}, "W"},
		"legacy row": {domain.PromptInstructions{Text: "L", PromptVersion: "g2-v1"}, "L"},
	} {
		tpl := base
		tpl.PromptInstructions = tc.pi
		req, err := buildGenerationRequest(d, tpl, []byte{1}, "fake")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if req.Prompt != tc.want || req.PromptVersion != tc.pi.PromptVersion {
			t.Fatalf("%s: prompt %q version %q, want %q", name, req.Prompt, req.PromptVersion, tc.want)
		}
	}
	tpl := base
	tpl.PromptInstructions = domain.PromptInstructions{Black: "B"}
	if _, err := buildGenerationRequest(d, tpl, []byte{1}, "fake"); err == nil {
		t.Fatal("black-only template: want error, generation has no white prompt")
	}
}

func TestBuildGenerationRequest_CarriesBottomTitle(t *testing.T) {
	t.Parallel()
	tpl := domain.Template{
		PromptInstructions: domain.PromptInstructions{White: "W", Black: "B", PromptVersion: "g2b-v1"},
		ModelParameters:    domain.ModelParameters{Model: "fake", Width: 64, Height: 64, Seed: 1},
	}
	d := domain.Design{Texts: map[string]string{"dog_name": "Burek", "bottom_title": "Kult Ciemnej Budy"}}
	req, err := buildGenerationRequest(d, tpl, []byte{1}, "fake")
	if err != nil || req.DogName != "Burek" || req.BottomTitle != "Kult Ciemnej Budy" {
		t.Fatalf("req = %+v err=%v", req, err)
	}
}

// Review fix: texts stored before C8 were not normalised; the prompt gets what validation approved.
func TestBuildGenerationRequest_NormalizesTexts(t *testing.T) {
	t.Parallel()
	tpl := domain.Template{
		PromptInstructions: domain.PromptInstructions{White: "W", Black: "B", PromptVersion: "g2b-v1"},
		ModelParameters:    domain.ModelParameters{Model: "fake", Width: 64, Height: 64, Seed: 1},
	}
	d := domain.Design{Texts: map[string]string{"dog_name": " Bu  rek ", "bottom_title": "Kult\t Ciemnej  Budy "}}
	req, err := buildGenerationRequest(d, tpl, []byte{1}, "fake")
	if err != nil || req.DogName != "Bu rek" || req.BottomTitle != "Kult Ciemnej Budy" {
		t.Fatalf("req = %+v err=%v", req, err)
	}
}
