package validate_test

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"math"
	"testing"

	"github.com/akarso/shopanda/plugins/metaldogs/domain"
	"github.com/akarso/shopanda/plugins/metaldogs/generation/validate"
)

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func fillRGBA(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func inkRGB(ink string) uint8 {
	if ink == domain.InkBlack {
		return 0
	}
	return 255
}

// inkArt is one ink on full transparency: a square over the middle half of the
// canvas; with alphaEdges its outline is the ink at alpha 128 (antialiasing).
func inkArt(w, h int, ink string, alphaEdges bool) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	v := inkRGB(ink)
	x0, x1, y0, y1 := w/4, 3*w/4, h/4, 3*h/4
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			a := uint8(255)
			if alphaEdges && (x == x0 || x == x1-1 || y == y0 || y == y1-1) {
				a = 128
			}
			img.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: a})
		}
	}
	return img
}

func cfg(w, h int) domain.OutputConfig {
	return domain.OutputConfig{CanvasWidth: w, CanvasHeight: h, Monochrome: true}
}

func TestValidate_WhiteAndBlackInkPass(t *testing.T) {
	t.Parallel()
	for _, ink := range []string{domain.InkWhite, domain.InkBlack} {
		got := validate.Validate(encodePNG(t, inkArt(32, 32, ink, true)), cfg(32, 32), ink)
		if got.Failed() || got.Status != validate.StatusPass || len(got.Codes) != 0 || len(got.Warnings) != 0 {
			t.Fatalf("ink %s: got = %+v", ink, got)
		}
	}
}

func TestValidate_DecodeFailed(t *testing.T) {
	t.Parallel()
	got := validate.Validate([]byte("not-a-png"), domain.OutputConfig{CanvasWidth: 1, CanvasHeight: 1}, domain.InkWhite)
	if !got.Failed() || len(got.Codes) != 1 || got.Codes[0] != validate.CodeDecodeFailed {
		t.Fatalf("got = %+v", got)
	}
	if got.Message != "png decode failed" {
		t.Fatalf("message leaked decode detail: %q", got.Message)
	}
}

func TestValidate_EmptyBytes(t *testing.T) {
	t.Parallel()
	got := validate.Validate(nil, domain.OutputConfig{CanvasWidth: 1, CanvasHeight: 1}, domain.InkWhite)
	if !got.Failed() || !contains(got.Codes, validate.CodeDecodeFailed) {
		t.Fatalf("got = %+v", got)
	}
}

func TestValidate_OversizeIHDR(t *testing.T) {
	t.Parallel()
	raw := rgbPNGWithDims(domain.MaxCanvasDimension+1, 1, 10, 20, 30)
	got := validate.Validate(raw, cfg(domain.MaxCanvasDimension+1, 1), domain.InkWhite)
	if !got.Failed() || !contains(got.Codes, validate.CodeDecodeFailed) {
		t.Fatalf("got = %+v", got)
	}
	if validate.HasUsefulAlpha(raw) {
		t.Fatal("HasUsefulAlpha must reject oversize IHDR")
	}
}

func TestValidate_DimensionsMismatch(t *testing.T) {
	t.Parallel()
	got := validate.Validate(encodePNG(t, inkArt(16, 16, domain.InkWhite, true)), cfg(32, 16), domain.InkWhite)
	if !got.Failed() || !contains(got.Codes, validate.CodeDimensionsMismatch) {
		t.Fatalf("got = %+v", got)
	}
}

func TestValidate_UnsetCanvas_FailClosed(t *testing.T) {
	t.Parallel()
	got := validate.Validate(encodePNG(t, inkArt(16, 16, domain.InkWhite, true)), domain.OutputConfig{Monochrome: true}, domain.InkWhite)
	if !got.Failed() || !contains(got.Codes, validate.CodeDimensionsMismatch) {
		t.Fatalf("unset canvas must fail closed, got %+v", got)
	}
}

func TestValidate_NotMonochrome(t *testing.T) {
	t.Parallel()
	img := fillRGBA(16, 16, color.RGBA{R: 255, G: 0, B: 0, A: 200})
	for i := 0; i < 16; i++ {
		img.SetRGBA(i, i, color.RGBA{R: uint8(i * 16), G: 0, B: uint8(255 - i*16), A: 200})
	}
	got := validate.Validate(encodePNG(t, img), cfg(16, 16), domain.InkWhite)
	if !got.Failed() || !contains(got.Codes, validate.CodeNotMonochrome) {
		t.Fatalf("got = %+v", got)
	}
}

func TestValidate_PremultipliedLowAlphaChroma(t *testing.T) {
	t.Parallel()
	// Color.RGBA() premultiplies: low A used to collapse chroma toward black and
	// falsely pass mono; it must fail after un-premultiply.
	img := inkArt(16, 16, domain.InkWhite, false)
	img.SetNRGBA(1, 1, color.NRGBA{R: 255, G: 0, B: 0, A: 16})
	got := validate.Validate(encodePNG(t, img), cfg(16, 16), domain.InkWhite)
	if !got.Failed() || !contains(got.Codes, validate.CodeNotMonochrome) {
		t.Fatalf("low-alpha chroma must fail mono, got %+v", got)
	}
}

func TestValidate_MonochromeLowAlphaToleranceEdge(t *testing.T) {
	t.Parallel()
	// At alpha 16 (MonochromeAlphaFloor) an 8-bit un-premultiply rounds straight
	// delta 17 down to 15 and would pass; the 16-bit comparison must still fail.
	// If the floor moves, keep the alpha at a value where 8-bit rounding hides it.
	img := inkArt(8, 8, domain.InkWhite, false)
	img.SetNRGBA(0, 0, color.NRGBA{R: 17, G: 0, B: 0, A: 16})
	got := validate.Validate(encodePNG(t, img), cfg(8, 8), domain.InkWhite)
	if !got.Failed() || !contains(got.Codes, validate.CodeNotMonochrome) {
		t.Fatalf("delta 17 at A=16 must fail mono, got %+v", got)
	}
}

func TestValidate_MonochromeTolerance_Boundary(t *testing.T) {
	t.Parallel()
	pass := inkArt(24, 24, domain.InkWhite, false)
	pass.SetNRGBA(12, 12, color.NRGBA{R: 239, G: 255, B: 239, A: 255}) // delta 16
	if got := validate.Validate(encodePNG(t, pass), cfg(24, 24), domain.InkWhite); got.Failed() {
		t.Fatalf("delta==16 should pass: %+v", got)
	}
	fail := inkArt(24, 24, domain.InkWhite, false)
	fail.SetNRGBA(12, 12, color.NRGBA{R: 238, G: 255, B: 238, A: 255}) // delta 17
	if got := validate.Validate(encodePNG(t, fail), cfg(24, 24), domain.InkWhite); !got.Failed() || !contains(got.Codes, validate.CodeNotMonochrome) {
		t.Fatalf("delta==17 should fail mono: %+v", got)
	}
}

// A model that ignored "transparent background": white ink on opaque black.
func TestValidate_OpaqueBackground_FailsTransparencyAndInk(t *testing.T) {
	t.Parallel()
	img := fillRGBA(32, 32, color.RGBA{A: 255})
	for y := 8; y < 24; y++ {
		for x := 8; x < 24; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	got := validate.Validate(encodePNG(t, img), cfg(32, 32), domain.InkWhite)
	if !got.Failed() || !contains(got.Codes, validate.CodeNoTransparency) || !contains(got.Codes, validate.CodeInkMismatch) {
		t.Fatalf("got = %+v", got)
	}
	if len(got.Warnings) != 0 {
		t.Fatalf("no_transparency is a hard failure, not a warning: %v", got.Warnings)
	}
}

func TestValidate_WrongInk(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ drawn, want string }{
		{domain.InkWhite, domain.InkBlack},
		{domain.InkBlack, domain.InkWhite},
	} {
		got := validate.Validate(encodePNG(t, inkArt(32, 32, tc.drawn, true)), cfg(32, 32), tc.want)
		if !got.Failed() || !contains(got.Codes, validate.CodeInkMismatch) {
			t.Fatalf("%s art checked as %s: got = %+v", tc.drawn, tc.want, got)
		}
	}
}

// 40x40 canvas, 20x20 ink square: 400 ink pixels, so 1% is 4 off-ink pixels.
func TestValidate_InkFractionBoundary(t *testing.T) {
	t.Parallel()
	withGrey := func(n int) []byte {
		img := inkArt(40, 40, domain.InkWhite, false)
		for i := 0; i < n; i++ {
			img.SetNRGBA(10+i, 10, color.NRGBA{R: 128, G: 128, B: 128, A: 255})
		}
		return encodePNG(t, img)
	}
	if got := validate.Validate(withGrey(4), cfg(40, 40), domain.InkWhite); got.Failed() {
		t.Fatalf("4 of 400 off-ink should pass: %+v", got)
	}
	if got := validate.Validate(withGrey(5), cfg(40, 40), domain.InkWhite); !got.Failed() || !contains(got.Codes, validate.CodeInkMismatch) {
		t.Fatalf("5 of 400 off-ink should fail ink_mismatch: %+v", got)
	}
}

func TestValidate_LowAlphaEdgesIgnored(t *testing.T) {
	t.Parallel()
	img := inkArt(32, 32, domain.InkWhite, true)
	for x := 0; x < 32; x++ {
		img.SetNRGBA(x, 0, color.NRGBA{R: 128, G: 128, B: 128, A: 127})
	}
	if got := validate.Validate(encodePNG(t, img), cfg(32, 32), domain.InkWhite); got.Failed() {
		t.Fatalf("grey below InkAlphaFloor should pass: %+v", got)
	}
}

func TestValidate_UnknownInkFailsClosed(t *testing.T) {
	t.Parallel()
	got := validate.Validate(encodePNG(t, inkArt(32, 32, domain.InkWhite, true)), cfg(32, 32), "red")
	if !got.Failed() || !contains(got.Codes, validate.CodeInkMismatch) {
		t.Fatalf("got = %+v", got)
	}
}

func TestValidate_FullyTransparent_Blank(t *testing.T) {
	t.Parallel()
	img := fillRGBA(16, 16, color.RGBA{R: 200, G: 10, B: 10, A: 0})
	got := validate.Validate(encodePNG(t, img), cfg(16, 16), domain.InkWhite)
	if !got.Failed() || !contains(got.Codes, validate.CodeBlankOrLowDetail) {
		t.Fatalf("fully transparent must be blank, got %+v", got)
	}
}

func TestValidate_SolidInkFill_Blank(t *testing.T) {
	t.Parallel()
	for _, ink := range []string{domain.InkWhite, domain.InkBlack} {
		v := inkRGB(ink)
		img := fillRGBA(16, 16, color.RGBA{R: v, G: v, B: v, A: 255})
		got := validate.Validate(encodePNG(t, img), cfg(16, 16), ink)
		if !got.Failed() || !contains(got.Codes, validate.CodeBlankOrLowDetail) {
			t.Fatalf("ink %s solid fill must be blank, got %+v", ink, got)
		}
	}
}

func TestValidate_TransparentSilhouette_PassesBlank(t *testing.T) {
	t.Parallel()
	got := validate.Validate(encodePNG(t, inkArt(32, 32, domain.InkWhite, false)), cfg(32, 32), domain.InkWhite)
	if got.Failed() {
		t.Fatalf("solid ink square on transparency should pass: %+v", got)
	}
}

func TestValidate_SkipsMonochromeWhenDisabled(t *testing.T) {
	t.Parallel()
	// Chroma 60 is within InkTolerance, so only the colour check can catch it.
	img := inkArt(16, 16, domain.InkWhite, false)
	img.SetNRGBA(8, 8, color.NRGBA{R: 255, G: 195, B: 255, A: 255})
	raw := encodePNG(t, img)
	if got := validate.Validate(raw, domain.OutputConfig{CanvasWidth: 16, CanvasHeight: 16}, domain.InkWhite); got.Failed() {
		t.Fatalf("Monochrome off: got = %+v", got)
	}
	if got := validate.Validate(raw, cfg(16, 16), domain.InkWhite); !got.Failed() || !contains(got.Codes, validate.CodeNotMonochrome) {
		t.Fatalf("Monochrome on: the same image must fail not_monochrome, got %+v", got)
	}
}

func contains(ss []string, want string) bool {
	for _, s := range ss {
		if s == want {
			return true
		}
	}
	return false
}

// rgbPNGWithDims builds a 1-pixel-row colour-type-2 PNG with arbitrary IHDR size
// (IDAT still encodes 1×1) so DecodeConfig can reject oversize bombs.
func rgbPNGWithDims(w, h int, r, g, b byte) []byte {
	var out bytes.Buffer
	out.Write([]byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a})
	writeTestPNGChunk(&out, "IHDR", func(p *bytes.Buffer) {
		_ = binary.Write(p, binary.BigEndian, uint32(w))
		_ = binary.Write(p, binary.BigEndian, uint32(h))
		p.WriteByte(8)
		p.WriteByte(2)
		p.WriteByte(0)
		p.WriteByte(0)
		p.WriteByte(0)
	})
	var raw bytes.Buffer
	raw.WriteByte(0)
	raw.WriteByte(r)
	raw.WriteByte(g)
	raw.WriteByte(b)
	var zbuf bytes.Buffer
	zw := zlib.NewWriter(&zbuf)
	_, _ = zw.Write(raw.Bytes())
	_ = zw.Close()
	writeTestPNGChunk(&out, "IDAT", func(p *bytes.Buffer) { p.Write(zbuf.Bytes()) })
	writeTestPNGChunk(&out, "IEND", func(p *bytes.Buffer) {})
	return out.Bytes()
}

func writeTestPNGChunk(out *bytes.Buffer, typ string, body func(*bytes.Buffer)) {
	var payload bytes.Buffer
	payload.WriteString(typ)
	body(&payload)
	_ = binary.Write(out, binary.BigEndian, uint32(payload.Len()-4))
	out.Write(payload.Bytes())
	crc := crc32.ChecksumIEEE(payload.Bytes())
	_ = binary.Write(out, binary.BigEndian, crc)
}

// Real antialiasing: a ring of grey at alpha 64 around the ink is an edge with a
// dark matte, not off-ink artwork; with thin line art it can exceed 1% of pixels.
func TestValidate_GreyAntialiasRingPasses(t *testing.T) {
	t.Parallel()
	img := inkArt(32, 32, domain.InkWhite, false)
	for i := 7; i <= 24; i++ {
		for _, p := range [][2]int{{i, 7}, {i, 24}, {7, i}, {24, i}} {
			img.SetNRGBA(p[0], p[1], color.NRGBA{R: 128, G: 128, B: 128, A: 64})
		}
	}
	if got := validate.Validate(encodePNG(t, img), cfg(32, 32), domain.InkWhite); got.Failed() {
		t.Fatalf("grey edge ring at alpha 64 should pass: %+v", got)
	}
}

// Review probe: a 4-pixel antialiased speck (5 colour levels over the tee) slipped
// past the former uniform-image gate.
func TestValidate_SpeckIsBlank(t *testing.T) {
	t.Parallel()
	img := image.NewNRGBA(image.Rect(0, 0, 256, 256))
	for i, a := range []uint8{255, 160, 96, 48} {
		img.SetNRGBA(100+i, 100, color.NRGBA{R: 255, G: 255, B: 255, A: a})
	}
	got := validate.Validate(encodePNG(t, img), cfg(256, 256), domain.InkWhite)
	if !got.Failed() || !contains(got.Codes, validate.CodeBlankOrLowDetail) {
		t.Fatalf("speck must be blank, got %+v", got)
	}
}

// Nothing reaches InkAlphaFloor: a faint grey checker (alpha 40/119) has no ink
// pixels to check, and its contrast clears the uniform-image gate.
func TestValidate_FaintOnlyIsBlank(t *testing.T) {
	t.Parallel()
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			a := uint8(40)
			if (x/4+y/4)%2 == 1 {
				a = 119
			}
			img.SetNRGBA(x, y, color.NRGBA{R: 128, G: 128, B: 128, A: a})
		}
	}
	for _, ink := range []string{domain.InkWhite, domain.InkBlack} {
		got := validate.Validate(encodePNG(t, img), cfg(32, 32), ink)
		if !got.Failed() || !contains(got.Codes, validate.CodeBlankOrLowDetail) {
			t.Fatalf("ink %s: faint-only art must be blank, got %+v", ink, got)
		}
	}
}

// 200x200 = 40000 pixels: MinInkCoverage 0.3% is 120 ink pixels.
func TestValidate_InkCoverageBoundary(t *testing.T) {
	t.Parallel()
	dots := func(n int) []byte {
		img := image.NewNRGBA(image.Rect(0, 0, 200, 200))
		for i := 0; i < n; i++ {
			img.SetNRGBA(i%100*2, i/100*2, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}
		return encodePNG(t, img)
	}
	if got := validate.Validate(dots(120), cfg(200, 200), domain.InkWhite); got.Failed() {
		t.Fatalf("120 of 40000 should pass: %+v", got)
	}
	if got := validate.Validate(dots(119), cfg(200, 200), domain.InkWhite); !got.Failed() || !contains(got.Codes, validate.CodeBlankOrLowDetail) {
		t.Fatalf("119 of 40000 should be blank: %+v", got)
	}
}

// 20x20 = 400 pixels: MaxInkCoverage 90% is 360 ink pixels.
func TestValidate_MaxInkCoverageBoundary(t *testing.T) {
	t.Parallel()
	fill := func(n int) []byte {
		img := image.NewNRGBA(image.Rect(0, 0, 20, 20))
		for i := 0; i < n; i++ {
			img.SetNRGBA(i%20, i/20, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}
		return encodePNG(t, img)
	}
	if got := validate.Validate(fill(360), cfg(20, 20), domain.InkWhite); got.Failed() {
		t.Fatalf("360 of 400 should pass: %+v", got)
	}
	if got := validate.Validate(fill(361), cfg(20, 20), domain.InkWhite); !got.Failed() || !contains(got.Codes, validate.CodeBlankOrLowDetail) {
		t.Fatalf("361 of 400 should be blank: %+v", got)
	}
}

// Review probe: a 3px ring of radius 300 and a 3x424 title stroke on 1024x1024,
// antialiased, is about 0.66% solid ink; thin line art that looks right.
func TestValidate_ThinLineArtPasses(t *testing.T) {
	t.Parallel()
	img := image.NewNRGBA(image.Rect(0, 0, 1024, 1024))
	white := func(a uint8) color.NRGBA { return color.NRGBA{R: 255, G: 255, B: 255, A: a} }
	for y := 0; y < 1024; y++ {
		for x := 0; x < 1024; x++ {
			dx, dy := float64(x-512), float64(y-460)
			d := math.Abs(math.Sqrt(dx*dx+dy*dy) - 300)
			switch {
			case d < 1.5:
				img.SetNRGBA(x, y, white(255))
			case d < 2.5:
				img.SetNRGBA(x, y, white(100))
			}
		}
	}
	for x := 300; x < 724; x++ {
		for y := 900; y < 903; y++ {
			img.SetNRGBA(x, y, white(255))
		}
		img.SetNRGBA(x, 899, white(100))
		img.SetNRGBA(x, 903, white(100))
	}
	if got := validate.Validate(encodePNG(t, img), cfg(1024, 1024), domain.InkWhite); got.Failed() {
		t.Fatalf("thin line art should pass: %+v", got)
	}
}

// Review probe: ink floods the canvas but a 2px margin with a 2px soft edge; the
// edge adds colour levels, so only a coverage maximum catches it.
func TestValidate_SoftEdgedFloodIsBlank(t *testing.T) {
	t.Parallel()
	img := image.NewNRGBA(image.Rect(0, 0, 256, 256))
	for y := 2; y < 254; y++ {
		for x := 2; x < 254; x++ {
			a := uint8(255)
			if edge := min(x-2, y-2, 253-x, 253-y); edge < 2 {
				a = uint8(60 + 80*edge)
			}
			img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: a})
		}
	}
	got := validate.Validate(encodePNG(t, img), cfg(256, 256), domain.InkWhite)
	if !got.Failed() || !contains(got.Codes, validate.CodeBlankOrLowDetail) {
		t.Fatalf("soft-edged flood must be blank, got %+v", got)
	}
}

// A colour fringe below MonochromeAlphaFloor is antialiasing bleed, too faint to
// print as colour; at the floor it counts.
func TestValidate_MonoIgnoresFaintFringe(t *testing.T) {
	t.Parallel()
	img := inkArt(16, 16, domain.InkWhite, false)
	img.SetNRGBA(1, 1, color.NRGBA{R: 255, G: 0, B: 0, A: 15})
	if got := validate.Validate(encodePNG(t, img), cfg(16, 16), domain.InkWhite); got.Failed() {
		t.Fatalf("red fringe at alpha 15 should pass: %+v", got)
	}
}
