// Package validate implements the G3/G6 deterministic checks on provider PNG output.
package validate

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"strings"

	"github.com/akarso/shopanda/plugins/metaldogs/domain"
)

// Status values for Result.
const (
	StatusPass = "pass"
	StatusFail = "fail"
)

// Validation code constants (docs/architecture/flows/generation-pipeline.md).
const (
	CodeDecodeFailed       = "decode_failed"
	CodeDimensionsMismatch = "dimensions_mismatch"
	CodeNotMonochrome      = "not_monochrome"
	CodeNoTransparency     = "no_transparency"
	CodeBlankOrLowDetail   = "blank_or_low_detail"
	CodeInkMismatch        = "ink_mismatch"
)

// InkTolerance is how far (8-bit, per channel) an ink pixel may sit from the
// ink: white ink needs min(r,g,b) >= 255-InkTolerance, black ink max(r,g,b) <=
// InkTolerance. With InkMismatchMaxFraction it allows for model noise; G1
// calibrates both on real output.
const InkTolerance = 64

// InkMismatchMaxFraction is the share of ink pixels (alpha >= InkAlphaFloor)
// that may be off-ink before the image fails ink_mismatch.
const InkMismatchMaxFraction = 0.01

// MonochromeTolerance is the max (maxRGB−minRGB) on 8-bit non-premultiplied
// channels for monochrome pass. Compared in 16-bit as Tolerance×0x101 so
// low-alpha fringe near the edge does not false-pass after round-trip.
const MonochromeTolerance = 16

// MinInkCoverage and MaxInkCoverage bound the share of the canvas covered by solid
// pixels (alpha >= InkAlphaFloor, whatever their colour; ink_mismatch checks the
// colour). Outside the band is blank_or_low_detail: below catches a fully
// transparent image, a speck and faint or ghosted output; above, a solid or
// soft-edged flood that would print as a rectangle. 0.3% keeps thin line art
// (a 3px ring on 1024x1024 is about 0.5%). Guesses until G1 calibrates them.
const (
	MinInkCoverage = 0.003
	MaxInkCoverage = 0.9
)

// InkAlphaFloor is the minimum 8-bit alpha for a pixel to count for the ink check.
// Antialiased edges below it often carry a dark or noisy matte; counted, they
// would fail thin line art that looks right.
const InkAlphaFloor = 128

// MonochromeAlphaFloor is the minimum 8-bit alpha for the colour check. Lower than
// InkAlphaFloor on purpose: colour at alpha 16 still shows, while fringe below it
// is antialiasing bleed that would fail good art.
const MonochromeAlphaFloor = 16

// Result is the outcome of Validate.
// Codes holds hard-fail codes; since G6 no check is soft, so Warnings stays empty
// (kept for the stored validation JSON and the eval report).
type Result struct {
	Status   string   `json:"status"` // pass | fail
	Codes    []string `json:"codes,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
	Message  string   `json:"message,omitempty"`
}

// Failed reports hard validation failure.
func (r Result) Failed() bool { return r.Status == StatusFail }

// Validate runs the checks against PNG bytes, the template output config and the
// job's ink (domain.InkWhite / domain.InkBlack); any other ink fails ink_mismatch.
func Validate(pngBytes []byte, cfg domain.OutputConfig, ink string) Result {
	img, err := decodePNGBounded(pngBytes)
	if err != nil {
		return Result{
			Status:  StatusFail,
			Codes:   []string{CodeDecodeFailed},
			Message: "png decode failed",
		}
	}

	var codes []string

	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	// Fail closed: both canvas edges must be positive (C4 must not pass partial cfg).
	if cfg.CanvasWidth <= 0 || cfg.CanvasHeight <= 0 || w != cfg.CanvasWidth || h != cfg.CanvasHeight {
		codes = append(codes, CodeDimensionsMismatch)
	}

	inkV, inkKnown := inkLevel(ink)
	hasAlpha := false
	monoFail := false
	inkN, offInk := 0, 0

	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r16, g16, b16, a16 := img.At(x, y).RGBA()
			if a16 < 0xffff {
				hasAlpha = true
			}
			a8 := uint8(a16 >> 8)
			rU, gU, bU := unpremultiply16(r16, g16, b16, a16)
			r8, g8, b8 := uint8(rU>>8), uint8(gU>>8), uint8(bU>>8)

			// Mono on un-premultiplied 16-bit channels (avoids 8-bit rounding
			// false-pass for low-A fringe near tolerance).
			if cfg.Monochrome && !monoFail && a8 >= MonochromeAlphaFloor {
				mx := max3u32(rU, gU, bU)
				mn := min3u32(rU, gU, bU)
				if mx-mn > uint32(MonochromeTolerance)*0x101 {
					monoFail = true
				}
			}
			if a8 >= InkAlphaFloor {
				inkN++
				if !onInk(r8, g8, b8, inkV) {
					offInk++
				}
			}
		}
	}

	if cfg.Monochrome && monoFail {
		codes = append(codes, CodeNotMonochrome)
	}
	if !hasAlpha {
		codes = append(codes, CodeNoTransparency)
	}
	if !inkKnown || float64(offInk) > InkMismatchMaxFraction*float64(inkN) {
		codes = append(codes, CodeInkMismatch)
	}
	n := float64(w * h)
	if coverage := float64(inkN) / n; coverage < MinInkCoverage || coverage > MaxInkCoverage {
		codes = append(codes, CodeBlankOrLowDetail)
	}

	if len(codes) > 0 {
		return Result{
			Status:  StatusFail,
			Codes:   codes,
			Message: "validation failed: " + strings.Join(codes, ", "),
		}
	}
	return Result{Status: StatusPass, Message: "validation passed"}
}

// inkLevel returns the ink's 8-bit grey level: 255 for white, 0 for black.
func inkLevel(ink string) (inkV uint8, ok bool) {
	switch ink {
	case domain.InkWhite:
		return 255, true
	case domain.InkBlack:
		return 0, true
	}
	return 0, false
}

func onInk(r, g, b, inkV uint8) bool {
	if inkV == 255 {
		return min(r, g, b) >= 255-InkTolerance
	}
	return max(r, g, b) <= InkTolerance
}

// decodePNGBounded rejects impossible/oversize IHDR before full decode.
func decodePNGBounded(pngBytes []byte) (image.Image, error) {
	cfg, err := png.DecodeConfig(bytes.NewReader(pngBytes))
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, fmt.Errorf("invalid dimensions")
	}
	if cfg.Width > domain.MaxCanvasDimension || cfg.Height > domain.MaxCanvasDimension {
		return nil, fmt.Errorf("dimensions exceed max")
	}
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		return nil, err
	}
	return img, nil
}

// unpremultiply16 recovers approximately non-premultiplied 16-bit RGB from
// color.Color.RGBA() (which is alpha-premultiplied in 16-bit).
func unpremultiply16(r16, g16, b16, a16 uint32) (r, g, b uint32) {
	if a16 == 0 {
		return 0, 0, 0
	}
	if a16 == 0xffff {
		return r16, g16, b16
	}
	return r16 * 0xffff / a16, g16 * 0xffff / a16, b16 * 0xffff / a16
}

func max3u32(a, b, c uint32) uint32 {
	m := a
	if b > m {
		m = b
	}
	if c > m {
		m = c
	}
	return m
}

func min3u32(a, b, c uint32) uint32 {
	m := a
	if b < m {
		m = b
	}
	if c < m {
		m = c
	}
	return m
}
