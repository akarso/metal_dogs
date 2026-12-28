package generation

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"time"

	"github.com/akarso/shopanda/plugins/metaldogs/domain"
	"github.com/akarso/shopanda/plugins/metaldogs/generation/validate"
)

const fakeModel = "fake-g0-v1"

type fakeProvider struct{}

// Fake returns the deterministic fixture ImageProvider (default everywhere).
func Fake() ImageProvider { return fakeProvider{} }

func (fakeProvider) Name() string { return "fake" }

func (fakeProvider) Generate(ctx context.Context, req GenerationRequest) (GenerationResult, error) {
	if err := ctx.Err(); err != nil {
		return GenerationResult{}, err
	}
	if len(req.PhotoBytes) == 0 {
		return GenerationResult{}, &ProviderError{Class: ErrorRejectedInput, Message: "photo bytes required"}
	}
	if len(req.PhotoBytes) > MaxPhotoBytes {
		return GenerationResult{}, &ProviderError{
			Class:   ErrorRejectedInput,
			Message: fmt.Sprintf("photo exceeds %d bytes", MaxPhotoBytes),
		}
	}
	if req.Prompt == "" {
		return GenerationResult{}, &ProviderError{Class: ErrorRejectedInput, Message: "prompt required"}
	}

	params := req.Parameters
	params.Normalize()
	if err := params.Validate(); err != nil {
		return GenerationResult{}, err
	}

	start := time.Now()
	img, hasAlpha, digest, err := renderFakePNG(req, params)
	if err != nil {
		return GenerationResult{}, &ProviderError{Class: ErrorPermanent, Message: err.Error()}
	}
	latency := time.Since(start)

	return GenerationResult{
		ImagePNG:       img,
		HasAlpha:       hasAlpha,
		Latency:        latency,
		CostMinorUnits: 0,
		ProviderReqID:  fmt.Sprintf("fake-%x", digest),
		Model:          fakeModel,
	}, nil
}

func renderFakePNG(req GenerationRequest, params Parameters) ([]byte, bool, []byte, error) {
	digest := requestDigest(req, params)

	// One ink on full transparency (ADR-0010), so G6 ink and blank checks pass;
	// a few pixels at alpha 200 stand in for antialiased edges.
	var ink uint8 = 255
	if req.Ink == domain.InkBlack {
		ink = 0
	}
	img := image.NewNRGBA(image.Rect(0, 0, params.Width, params.Height))
	for y := 0; y < params.Height; y++ {
		for x := 0; x < params.Width; x++ {
			if (int(digest[0])+x*7+y*11+int(digest[(x+y)%len(digest)]))%3 != 0 {
				continue
			}
			a := uint8(255)
			if (x+y)%7 == 0 {
				a = 200
			}
			img.SetNRGBA(x, y, color.NRGBA{R: ink, G: ink, B: ink, A: a})
		}
	}
	// Whatever the digest, one solid ink pixel and one clear corner, so even a
	// 2x2 canvas passes validation. 1x1 cannot be ink on transparency and fails,
	// which TestRun_ValidationFail_MarksSample relies on.
	img.SetNRGBA(params.Width/2, params.Height/2, color.NRGBA{R: ink, G: ink, B: ink, A: 255})
	img.SetNRGBA(0, 0, color.NRGBA{})

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, false, nil, err
	}
	pngBytes := buf.Bytes()
	return pngBytes, validate.HasUsefulAlpha(pngBytes), digest, nil
}
