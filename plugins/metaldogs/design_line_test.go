package metaldogs

import (
	"testing"
	"time"

	"github.com/akarso/shopanda/plugins/metaldogs/domain"
	"github.com/akarso/shopanda/plugins/metaldogs/ports"
)

func TestValidateDesignLine(t *testing.T) {
	now := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	approved := domain.Design{Status: domain.DesignApproved, ExpiresAt: now.Add(time.Hour)}
	const (
		blackM   = "MDOGS-TEE-BLK-M"
		whiteM   = "MDOGS-TEE-WHT-M"
		mismatch = "tee colour does not match the design"
		noColour = "variant has no tee colour"
	)

	cases := []struct {
		name    string
		id      string
		present bool
		sku     string // "" = black M; "-" = no SKU
		design  domain.Design
		found   bool
		code    string
		message string
	}{
		{name: "missing", present: false, code: ports.DesignRequiredCode, message: "design required"},
		{name: "blank", id: "  ", present: true, code: ports.DesignRequiredCode, message: "design required"},
		{name: "approved", id: "design-a", present: true, design: approved, found: true},
		{name: "ordered", id: "design-a", present: true, design: domain.Design{Status: domain.DesignOrdered, ExpiresAt: now.Add(time.Hour)}, found: true},
		{name: "draft", id: "design-a", present: true, design: domain.Design{Status: domain.DesignDraft, ExpiresAt: now.Add(time.Hour)}, found: true, code: ports.DesignNotApprovedCode, message: "design is not approved"},
		{name: "generating", id: "design-a", present: true, design: domain.Design{Status: domain.DesignGenerating, ExpiresAt: now.Add(time.Hour)}, found: true, code: ports.DesignNotApprovedCode, message: "design is not approved"},
		{name: "generation failed", id: "design-a", present: true, design: domain.Design{Status: domain.DesignGenerationFailed, ExpiresAt: now.Add(time.Hour)}, found: true, code: ports.DesignNotApprovedCode, message: "design is not approved"},
		{name: "preview ready", id: "design-a", present: true, design: domain.Design{Status: domain.DesignPreviewReady, ExpiresAt: now.Add(time.Hour)}, found: true, code: ports.DesignNotApprovedCode, message: "design is not approved"},
		{name: "expired status", id: "design-a", present: true, design: domain.Design{Status: domain.DesignExpired, ExpiresAt: now.Add(time.Hour)}, found: true, code: ports.DesignExpiredCode, message: "design has expired"},
		{name: "expired clock", id: "design-a", present: true, design: domain.Design{Status: domain.DesignApproved, ExpiresAt: now.Add(-time.Minute)}, found: true, code: ports.DesignExpiredCode, message: "design has expired"},
		{name: "unknown", id: "design-a", present: true, found: false, code: ports.DesignNotFoundCode, message: "design not found"},
		// E7: the variant's tee colour (read from its SKU) must match the design's.
		{name: "black tee on black", id: "design-a", present: true, design: domain.Design{Status: domain.DesignApproved, TeeColour: domain.TeeBlack, ExpiresAt: now.Add(time.Hour)}, found: true},
		{name: "pre-C8 design on black", id: "design-a", present: true, sku: blackM, design: approved, found: true},
		{name: "white tee on white", id: "design-a", present: true, sku: whiteM, design: domain.Design{Status: domain.DesignApproved, TeeColour: domain.TeeWhite, ExpiresAt: now.Add(time.Hour)}, found: true},
		{name: "ordered white tee on white", id: "design-a", present: true, sku: whiteM, design: domain.Design{Status: domain.DesignOrdered, TeeColour: domain.TeeWhite, ExpiresAt: now.Add(time.Hour)}, found: true},
		{name: "white tee on black", id: "design-a", present: true, design: domain.Design{Status: domain.DesignApproved, TeeColour: domain.TeeWhite, ExpiresAt: now.Add(time.Hour)}, found: true, code: ports.DesignMismatchCode, message: mismatch},
		{name: "ordered white tee on black", id: "design-a", present: true, design: domain.Design{Status: domain.DesignOrdered, TeeColour: domain.TeeWhite, ExpiresAt: now.Add(time.Hour)}, found: true, code: ports.DesignMismatchCode, message: mismatch},
		{name: "black tee on white", id: "design-a", present: true, sku: whiteM, design: domain.Design{Status: domain.DesignApproved, TeeColour: domain.TeeBlack, ExpiresAt: now.Add(time.Hour)}, found: true, code: ports.DesignMismatchCode, message: mismatch},
		{name: "pre-C8 design on white", id: "design-a", present: true, sku: whiteM, design: approved, found: true, code: ports.DesignMismatchCode, message: mismatch},
		{name: "pre-E7 size-only sku", id: "design-a", present: true, sku: "MDOGS-TEE-M", design: approved, found: true, code: ports.DesignMismatchCode, message: noColour},
		{name: "no sku", id: "design-a", present: true, sku: "-", design: approved, found: true, code: ports.DesignMismatchCode, message: noColour},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sku := tc.sku
			switch sku {
			case "":
				sku = blackM
			case "-":
				sku = ""
			}
			issue, blocked := validateDesignLine(designLineInput{
				Now: now, DesignID: tc.id, Present: tc.present, Design: tc.design, Found: tc.found, VariantSKU: sku,
			})
			if tc.code == "" {
				if blocked || issue != (designLineIssue{}) {
					t.Fatalf("issue=%+v blocked=%v", issue, blocked)
				}
				return
			}
			if !blocked || issue.Code != tc.code || issue.Message != tc.message {
				t.Fatalf("issue=%+v blocked=%v", issue, blocked)
			}
		})
	}
}
