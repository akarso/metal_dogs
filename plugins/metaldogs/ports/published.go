package ports

import (
	"strings"
	"time"

	"github.com/akarso/shopanda/plugins/metaldogs/domain"
)

// Published* nested types are port-owned (no json tags). Domain JSON tags never
// sit on the public-read model; adapters map DB jsonb → these fields, httpapi
// maps to transport DTOs.

type PublishedPhotoRequirements struct {
	Pose           string
	BackgroundHint string
	LightingHint   string
}

type PublishedEditableText struct {
	Key            string
	Role           string
	MaxLength      int
	AllowedCharset string
	Options        []string
	AllowCustom    bool
}

type PublishedFixedText struct {
	Key   string
	Value string
}

type PublishedTextFields struct {
	Editable []PublishedEditableText
	Fixed    []PublishedFixedText
}

type PublishedPrintArea struct {
	X, Y, Width, Height int
}

type PublishedOutputConfig struct {
	CanvasWidth  int
	CanvasHeight int
	Monochrome   bool
	PrintArea    PublishedPrintArea
}

// PublishedTemplate is the public-read projection of a published catalog row.
// It never carries prompts, model parameters, content hashes, or file paths.
type PublishedTemplate struct {
	ID                string
	Slug              string
	Title             map[string]string
	Genre             string
	StyleCategory     string
	Version           int
	PublishedAt       *time.Time
	PhotoRequirements PublishedPhotoRequirements
	TextFields        PublishedTextFields
	OutputConfig      PublishedOutputConfig
	// TeeColours the template offers (C8): black always (white ink is required), white
	// only when the row has a black-ink prompt. Prompts themselves never leave the server.
	TeeColours []string
	// TeeColoursDisabled the template could offer but a setting hides
	// (white_tee_enabled off); refused as "disabled", not "unavailable".
	TeeColoursDisabled []string
}

// TeeColoursFor lists the tee colours a template row offers from whether it has a
// black-ink prompt; adapters that do not load prompts pass that flag alone.
func TeeColoursFor(hasBlackPrompt bool) []string {
	if hasBlackPrompt {
		return []string{domain.TeeBlack, domain.TeeWhite}
	}
	return []string{domain.TeeBlack}
}

// PublishedFromDomain copies only guest-safe fields from a full domain Template
// (for test fakes and adapters that already hold a domain row).
func PublishedFromDomain(t domain.Template) PublishedTemplate {
	editable := make([]PublishedEditableText, 0, len(t.TextFields.Editable))
	for _, e := range t.TextFields.Editable {
		editable = append(editable, PublishedEditableText{
			Key: e.Key, Role: e.Role, MaxLength: e.MaxLength, AllowedCharset: e.AllowedCharset,
			Options: append([]string(nil), e.Options...), AllowCustom: e.AllowCustom,
		})
	}
	fixed := make([]PublishedFixedText, 0, len(t.TextFields.Fixed))
	for _, f := range t.TextFields.Fixed {
		fixed = append(fixed, PublishedFixedText{Key: f.Key, Value: f.Value})
	}
	return PublishedTemplate{
		ID: t.ID, Slug: t.Slug, Title: copyTitle(t.Title), Genre: t.Genre, StyleCategory: t.StyleCategory,
		Version: t.Version, PublishedAt: t.PublishedAt,
		PhotoRequirements: PublishedPhotoRequirements{
			Pose: t.PhotoRequirements.Pose, BackgroundHint: t.PhotoRequirements.BackgroundHint,
			LightingHint: t.PhotoRequirements.LightingHint,
		},
		TextFields: PublishedTextFields{Editable: editable, Fixed: fixed},
		TeeColours: TeeColoursFor(strings.TrimSpace(t.PromptInstructions.Black) != ""),
		OutputConfig: PublishedOutputConfig{
			CanvasWidth: t.OutputConfig.CanvasWidth, CanvasHeight: t.OutputConfig.CanvasHeight,
			Monochrome: t.OutputConfig.Monochrome,
			PrintArea: PublishedPrintArea{
				X: t.OutputConfig.PrintArea.X, Y: t.OutputConfig.PrintArea.Y,
				Width: t.OutputConfig.PrintArea.Width, Height: t.OutputConfig.PrintArea.Height,
			},
		},
	}
}

func copyTitle(in map[string]string) map[string]string {
	if in == nil {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
