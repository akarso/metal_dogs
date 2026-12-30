package domain

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Tee colours (C8, ADR-0010): each is printed with the other ink.
const (
	TeeBlack = "black"
	TeeWhite = "white"
)

// ErrInvalidTeeColour reasons.
const (
	TeeReasonMissing     = "missing"
	TeeReasonUnknown     = "unknown"
	TeeReasonUnavailable = "unavailable" // the template has no prompt for that ink
	TeeReasonDisabled    = "disabled"    // the template can, but white_tee_enabled is off
)

// ErrInvalidTeeColour says why a tee colour cannot be used.
type ErrInvalidTeeColour struct {
	Reason string
}

func (e *ErrInvalidTeeColour) Error() string {
	return fmt.Sprintf("invalid tee colour: %s", e.Reason)
}

// InkFor returns the ink printed on tee: white on black, black on white.
func InkFor(tee string) (string, error) {
	switch tee {
	case TeeBlack:
		return InkWhite, nil
	case TeeWhite:
		return InkBlack, nil
	case "":
		return "", &ErrInvalidTeeColour{Reason: TeeReasonMissing}
	default:
		return "", &ErrInvalidTeeColour{Reason: TeeReasonUnknown}
	}
}

// EffectiveTeeColour reads a stored tee colour; rows written before C8 have none and are
// black tees.
func EffectiveTeeColour(stored string) string {
	if strings.TrimSpace(stored) == "" {
		return TeeBlack
	}
	return stored
}

// EffectiveInk reads a stored ink; jobs written before C8 have none and used white ink.
func EffectiveInk(stored string) string {
	if strings.TrimSpace(stored) == "" {
		return InkWhite
	}
	return stored
}

// InkForStoredTee is the ink that goes with a stored tee colour; a row written
// before C8 has none and is a black tee (white ink). A value the database CHECK
// would refuse is an *ErrInvalidTeeColour (reason unknown), never a silent "".
func InkForStoredTee(stored string) (string, error) {
	return InkFor(EffectiveTeeColour(stored))
}

// CustomTeeParentSKU is the parent SKU of the custom tee (E1 seed).
const CustomTeeParentSKU = "MDOGS-TEE"

// Tee colour codes in a variant SKU (E7): <parent>-<code>-<size>.
const (
	teeSKUCodeBlack = "BLK"
	teeSKUCodeWhite = "WHT"
)

// teeSizePattern is a size in a variant SKU: capital letters and digits.
const teeSizePattern = `[A-Z0-9]+`

var (
	teeVariantSKU = regexp.MustCompile(`^` + CustomTeeParentSKU + `-(` + teeSKUCodeBlack + `|` + teeSKUCodeWhite + `)-` + teeSizePattern + `$`)
	teeSize       = regexp.MustCompile(`^` + teeSizePattern + `$`)
)

// ValidTeeSize reports whether size can stand in a variant SKU the sale check reads.
func ValidTeeSize(size string) bool {
	return teeSize.MatchString(size)
}

// VariantTeeColour reads the tee colour of a custom-tee variant from its SKU.
// The catalog port has no variant attributes, so the SKU carries the colour.
// A SKU outside the scheme (a pre-E7 size-only SKU, a renamed one) has none.
func VariantTeeColour(sku string) (string, bool) {
	m := teeVariantSKU.FindStringSubmatch(sku)
	if m == nil {
		return "", false
	}
	if m[1] == teeSKUCodeWhite {
		return TeeWhite, true
	}
	return TeeBlack, true
}

// Refusal texts for a custom-tee line whose variant does not fit the design (code design_mismatch).
const (
	TeeMismatchMessage = "tee colour does not match the design"
	TeeNoColourMessage = "variant has no tee colour"
)

// TeeLineRefusal is why a design with this stored tee colour does not fit the
// variant with this SKU; "" when it fits. A SKU with no readable colour (a pre-E7
// size-only SKU, one renamed in admin) never fits; a design from before C8 is a
// black tee.
func TeeLineRefusal(variantSKU, storedTee string) string {
	tee, readable := VariantTeeColour(variantSKU)
	if !readable {
		return TeeNoColourMessage
	}
	if tee != EffectiveTeeColour(storedTee) {
		return TeeMismatchMessage
	}
	return ""
}

// TeeSKU builds a variant SKU: parent, colour code, size.
func TeeSKU(parentSKU, tee, size string) (string, error) {
	var code string
	switch tee {
	case TeeBlack:
		code = teeSKUCodeBlack
	case TeeWhite:
		code = teeSKUCodeWhite
	case "":
		return "", &ErrInvalidTeeColour{Reason: TeeReasonMissing}
	default:
		return "", &ErrInvalidTeeColour{Reason: TeeReasonUnknown}
	}
	return parentSKU + "-" + code + "-" + size, nil
}

// checkStoredTeeColour accepts a known tee colour or "" (a row written before C8).
func checkStoredTeeColour(owner, tee string) error {
	if tee == "" {
		return nil
	}
	if _, err := InkFor(tee); err != nil {
		return fmt.Errorf("%s: %w", owner, err)
	}
	return nil
}

// ApplyTeeColour sets the tee colour while editable (preview/failed → draft). The same
// value is a no-op and keeps the status.
func (d *Design) ApplyTeeColour(tee string, at time.Time) error {
	if err := d.AssertEditable("tee_colour"); err != nil {
		return err
	}
	if _, err := InkFor(tee); err != nil {
		return err
	}
	if d.TeeColour == tee {
		return nil
	}
	d.TeeColour = tee
	if d.Status == DesignPreviewReady || d.Status == DesignGenerationFailed {
		d.Status = DesignDraft
	}
	d.UpdatedAt = at.UTC()
	return nil
}
