package generation_test

import (
	"bytes"
	"context"
	"errors"
	"image/color"
	"image/png"
	"testing"

	"github.com/akarso/shopanda/plugins/metaldogs/domain"
	"github.com/akarso/shopanda/plugins/metaldogs/generation"
	"github.com/akarso/shopanda/plugins/metaldogs/generation/validate"
)

func TestFake_Generate_Deterministic(t *testing.T) {
	t.Parallel()
	p := generation.Fake()
	req := generation.GenerationRequest{
		PhotoBytes:    []byte{0xff, 0xd8, 0xff},
		PhotoName:     "dog.jpg",
		Prompt:        "metal dog",
		PromptVersion: "g0-v1",
		DogName:       "Burek",
		Parameters:    generation.Parameters{Width: 16, Height: 16, Seed: 7},
	}
	a, err := p.Generate(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	b, err := p.Generate(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.ImagePNG, b.ImagePNG) {
		t.Fatal("expected identical PNG for identical request")
	}
	if a.ProviderReqID != b.ProviderReqID || a.ProviderReqID == "" {
		t.Fatalf("ProviderReqID = %q / %q", a.ProviderReqID, b.ProviderReqID)
	}
	img, err := png.Decode(bytes.NewReader(a.ImagePNG))
	if err != nil {
		t.Fatal(err)
	}
	if got := img.Bounds(); got.Dx() != 16 || got.Dy() != 16 {
		t.Fatalf("bounds = %v, want 16x16", got)
	}
}

func TestFake_HasAlpha_MatchesFinalBytes(t *testing.T) {
	t.Parallel()
	// On ≤5×5 canvases the opaque border overwrites every translucent candidate;
	// HasAlpha must reflect final PNG bytes, not the pre-border paint flag.
	for _, dim := range []int{4, 5, 8} {
		res, err := generation.Fake().Generate(context.Background(), generation.GenerationRequest{
			PhotoBytes: []byte{1, 2, 3, 4},
			Prompt:     "p",
			Parameters: generation.Parameters{Width: dim, Height: dim, Seed: 1},
		})
		if err != nil {
			t.Fatal(err)
		}
		useful := validate.HasUsefulAlpha(res.ImagePNG)
		if res.HasAlpha != useful {
			t.Fatalf("dim=%d HasAlpha=%v HasUsefulAlpha=%v", dim, res.HasAlpha, useful)
		}
	}
}

func TestFake_ProviderReqID_DistinguishesSeeds(t *testing.T) {
	t.Parallel()
	p := generation.Fake()
	base := generation.GenerationRequest{
		PhotoBytes:    []byte{1, 2, 3},
		PhotoName:     "dog.jpg",
		Prompt:        "p",
		PromptVersion: "v1",
		Parameters:    generation.Parameters{Width: 8, Height: 8, Seed: 1},
	}
	a, err := p.Generate(context.Background(), base)
	if err != nil {
		t.Fatal(err)
	}
	base.Parameters.Seed = 257 // same as 1 mod 256 — must not collide
	b, err := p.Generate(context.Background(), base)
	if err != nil {
		t.Fatal(err)
	}
	if a.ProviderReqID == b.ProviderReqID {
		t.Fatalf("seeds 1 and 257 collided: %s", a.ProviderReqID)
	}
	if bytes.Equal(a.ImagePNG, b.ImagePNG) {
		t.Fatal("PNG pixels collided for seeds 1 and 257")
	}
}

func TestFake_Generate_RejectsEmptyPhotoBytes(t *testing.T) {
	t.Parallel()
	_, err := generation.Fake().Generate(context.Background(), generation.GenerationRequest{
		PhotoName: "x.jpg",
		Prompt:    "p",
	})
	pe, ok := err.(*generation.ProviderError)
	if !ok || pe.Class != generation.ErrorRejectedInput {
		t.Fatalf("err = %v, want rejected_input ProviderError", err)
	}
}

func TestFake_Generate_RejectsEmptyPrompt(t *testing.T) {
	t.Parallel()
	_, err := generation.Fake().Generate(context.Background(), generation.GenerationRequest{
		PhotoBytes: []byte{1},
		PhotoName:  "x.jpg",
	})
	pe, ok := err.(*generation.ProviderError)
	if !ok || pe.Class != generation.ErrorRejectedInput {
		t.Fatalf("err = %v, want rejected_input ProviderError", err)
	}
}

func TestFake_Generate_RejectsOversize(t *testing.T) {
	t.Parallel()
	_, err := generation.Fake().Generate(context.Background(), generation.GenerationRequest{
		PhotoBytes: []byte{1},
		Prompt:     "p",
		Parameters: generation.Parameters{Width: generation.MaxDimension + 1, Height: 64},
	})
	if generation.ClassifyError(err) != generation.ErrorRejectedInput {
		t.Fatalf("err = %v, want rejected_input", err)
	}
}

func TestFake_Generate_RejectsHugePhoto(t *testing.T) {
	t.Parallel()
	huge := make([]byte, generation.MaxPhotoBytes+1)
	_, err := generation.Fake().Generate(context.Background(), generation.GenerationRequest{
		PhotoBytes: huge,
		Prompt:     "p",
		Parameters: generation.Parameters{Width: 4, Height: 4},
	})
	if generation.ClassifyError(err) != generation.ErrorRejectedInput {
		t.Fatalf("err = %v, want rejected_input", err)
	}
}

func TestFake_Generate_ContextCanceled(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := generation.Fake().Generate(ctx, generation.GenerationRequest{
		PhotoBytes: []byte{1},
		Prompt:     "p",
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if generation.ClassifyError(err) != generation.ErrorCanceled {
		t.Fatalf("class = %s", generation.ClassifyError(err))
	}
}

func TestLookup_FakeDefault(t *testing.T) {
	t.Parallel()
	p, err := generation.Lookup("")
	if err != nil || p.Name() != "fake" {
		t.Fatalf("Lookup(\"\") = (%v, %v)", p, err)
	}
	if _, err := generation.Lookup("openai"); err == nil {
		t.Fatal("expected unknown provider error")
	}
}

func TestClassifyError_WrappedProviderError(t *testing.T) {
	t.Parallel()
	inner := &generation.ProviderError{Class: generation.ErrorRateLimited, Message: "slow"}
	wrapped := errors.Join(errors.New("adapter"), inner)
	if generation.ClassifyError(wrapped) != generation.ErrorRateLimited {
		t.Fatalf("class = %s", generation.ClassifyError(wrapped))
	}
}

func TestFake_ProviderReqID_DistinguishesBottomTitle(t *testing.T) {
	t.Parallel()
	base := generation.GenerationRequest{
		PhotoBytes: []byte{1, 2, 3}, PhotoName: "p.png", Prompt: "P", PromptVersion: "v", DogName: "Burek",
		Parameters: generation.Parameters{Width: 64, Height: 64, Seed: 1},
	}
	other := base
	other.BottomTitle = "Kult Ciemnej Budy"
	a, err := generation.Fake().Generate(context.Background(), base)
	if err != nil {
		t.Fatal(err)
	}
	b, err := generation.Fake().Generate(context.Background(), other)
	if err != nil {
		t.Fatal(err)
	}
	if a.ProviderReqID == b.ProviderReqID {
		t.Fatal("bottom title must change the request fingerprint")
	}
}

func TestFake_DrawsInkOnTransparency(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		ink  string
		want uint8
	}{{domain.InkWhite, 255}, {domain.InkBlack, 0}} {
		res, err := generation.Fake().Generate(context.Background(), generation.GenerationRequest{
			PhotoBytes: []byte{1, 2, 3}, Prompt: "p", Ink: tc.ink,
			Parameters: generation.Parameters{Width: 32, Height: 32, Seed: 3},
		})
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(res.ImagePNG))
		if err != nil {
			t.Fatal(err)
		}
		clear, solid := false, false
		for y := 0; y < 32; y++ {
			for x := 0; x < 32; x++ {
				c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
				switch {
				case c.A == 0:
					clear = true
				case c.A == 255:
					solid = true
				}
				if c.A >= 16 && (c.R != tc.want || c.G != tc.want || c.B != tc.want) {
					t.Fatalf("ink %s: pixel (%d,%d) = %+v, want RGB %d", tc.ink, x, y, c, tc.want)
				}
			}
		}
		if !clear || !solid {
			t.Fatalf("ink %s: transparent=%v opaque=%v, want both", tc.ink, clear, solid)
		}
	}
}

func TestFake_InkChangesOutput(t *testing.T) {
	t.Parallel()
	req := generation.GenerationRequest{
		PhotoBytes: []byte{1, 2, 3}, Prompt: "p", Ink: domain.InkWhite,
		Parameters: generation.Parameters{Width: 16, Height: 16, Seed: 1},
	}
	white, err := generation.Fake().Generate(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	req.Ink = domain.InkBlack
	black, err := generation.Fake().Generate(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if white.ProviderReqID == black.ProviderReqID || bytes.Equal(white.ImagePNG, black.ImagePNG) {
		t.Fatalf("white and black ink gave the same output: %s", white.ProviderReqID)
	}
}

// The fake must always produce artwork its own validation accepts, whatever
// the seed, even on tiny canvases.
func TestFake_TinyCanvasesPassValidation(t *testing.T) {
	t.Parallel()
	for _, ink := range []string{domain.InkWhite, domain.InkBlack} {
		for dim := 2; dim <= 8; dim++ {
			for seed := int64(0); seed < 30; seed++ {
				res, err := generation.Fake().Generate(context.Background(), generation.GenerationRequest{
					PhotoBytes: []byte{1, 2, 3}, Prompt: "p", Ink: ink,
					Parameters: generation.Parameters{Width: dim, Height: dim, Seed: seed},
				})
				if err != nil {
					t.Fatal(err)
				}
				got := validate.Validate(res.ImagePNG, domain.OutputConfig{CanvasWidth: dim, CanvasHeight: dim, Monochrome: true}, ink)
				if got.Failed() {
					t.Fatalf("ink %s %dx%d seed %d: %+v", ink, dim, dim, seed, got)
				}
			}
		}
	}
}
