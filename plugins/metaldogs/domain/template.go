// Package domain holds Metal Dogs domain types (G2+).
package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// Template status values (snake_case).
const (
	TemplateDraft     = "draft"
	TemplatePublished = "published"
	TemplateRetired   = "retired"
)

// MaxCanvasDimension caps template canvas size (aligned with generation.MaxDimension).
const MaxCanvasDimension = 2048

// Allowed photo poses for Template.PhotoRequirements.Pose.
var AllowedPoses = map[string]struct{}{
	"head_front":        {},
	"head_angle":        {},
	"full_body_profile": {},
	"full_body_front":   {},
	"other":             {},
}

// AllowedCharsets for editable text fields.
var AllowedCharsets = map[string]struct{}{
	"latin_polish": {},
	"latin":        {},
	"ascii":        {},
}

var slugRE = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// Template is a versioned catalog definition (file ↔ DB).
type Template struct {
	ID                   string
	Slug                 string
	Title                map[string]string // display title per language; pl required
	Status               string
	Genre                string
	StyleCategory        string
	Version              int
	ContentHash          string
	PromptInstructions   PromptInstructions
	ModelParameters      ModelParameters
	PhotoRequirements    PhotoRequirements
	TextFields           TextFields
	OutputConfig         OutputConfig
	ReferenceAssetID     string // optional UUID; empty until asset ingest
	ThumbnailAssetID     string
	ReferencePatternPath string // file-relative; not an asset id
	ThumbnailPath        string
	CreatedAt            time.Time
	PublishedAt          *time.Time
}

// Ink colours (ADR-0010): white artwork for the black tee, black artwork for the white tee.
const (
	InkWhite = "white"
	InkBlack = "black"
)

// Editable text roles (G2b): the dog's name at the top, a title at the bottom.
const (
	RoleTopName     = "top_name"
	RoleBottomTitle = "bottom_title"
)

// Bottom title limits (G2b). Options are printed as written, so they obey the same limits.
const (
	DefaultBottomTitleMaxLength = 30
	MaxBottomTitleLength        = 40
	MaxDogNameLength            = 40 // also the cart-line label's limit (S5)
	MaxBottomTitleOptions       = 12
)

// PromptInstructions are server-only generation instructions, one prompt per ink.
// Text is the pre-G2b single prompt: still decoded from stored rows (read as the white
// prompt), refused on load.
type PromptInstructions struct {
	Text          string `json:"text,omitempty" yaml:"text,omitempty"`
	White         string `json:"white" yaml:"white"`
	Black         string `json:"black" yaml:"black"`
	PromptVersion string `json:"prompt_version" yaml:"prompt_version"`
}

// ForInk returns the trimmed prompt for ink. A pre-G2b row's single prompt counts as white.
func (p PromptInstructions) ForInk(ink string) (string, error) {
	var prompt string
	switch ink {
	case InkWhite:
		prompt = strings.TrimSpace(p.White)
		if prompt == "" {
			prompt = strings.TrimSpace(p.Text)
		}
	case InkBlack:
		prompt = strings.TrimSpace(p.Black)
	default:
		return "", fmt.Errorf("template: unknown ink %q", ink)
	}
	if prompt == "" {
		return "", fmt.Errorf("template: no %s prompt", ink)
	}
	return prompt, nil
}

// ModelParameters are server-only model knobs.
type ModelParameters struct {
	Model  string `json:"model" yaml:"model"`
	Width  int    `json:"width" yaml:"width"`
	Height int    `json:"height" yaml:"height"`
	Seed   int64  `json:"seed" yaml:"seed"`
}

// PhotoRequirements describe the expected customer photo.
type PhotoRequirements struct {
	Pose           string `json:"pose" yaml:"pose"`
	BackgroundHint string `json:"background_hint" yaml:"background_hint"`
	LightingHint   string `json:"lighting_hint" yaml:"lighting_hint"`
}

// TextFields holds editable and fixed text definitions.
type TextFields struct {
	Editable []EditableText `json:"editable" yaml:"editable"`
	Fixed    []FixedText    `json:"fixed" yaml:"fixed"`
}

// EditableText is a customer-editable field (e.g. dog_name). Role says where it prints;
// a bottom_title has predefined Options and may AllowCustom text.
type EditableText struct {
	Key            string   `json:"key" yaml:"key"`
	Role           string   `json:"role" yaml:"role"`
	MaxLength      int      `json:"max_length" yaml:"max_length"`
	AllowedCharset string   `json:"allowed_charset" yaml:"allowed_charset"`
	Options        []string `json:"options,omitempty" yaml:"options,omitempty"`
	AllowCustom    bool     `json:"allow_custom,omitempty" yaml:"allow_custom,omitempty"`
}

// EditableByRole returns the editable field with role, if any.
func (t Template) EditableByRole(role string) (EditableText, bool) {
	for _, e := range t.TextFields.Editable {
		if e.Role == role {
			return e, true
		}
	}
	return EditableText{}, false
}

// FixedText is non-editable template copy.
type FixedText struct {
	Key   string `json:"key" yaml:"key"`
	Value string `json:"value" yaml:"value"`
}

// OutputConfig describes canvas / print / monochrome.
type OutputConfig struct {
	CanvasWidth  int       `json:"canvas_width" yaml:"canvas_width"`
	CanvasHeight int       `json:"canvas_height" yaml:"canvas_height"`
	Monochrome   bool      `json:"monochrome" yaml:"monochrome"`
	PrintArea    PrintArea `json:"print_area" yaml:"print_area"`
}

// PrintArea is the print rectangle in canvas pixels.
type PrintArea struct {
	X      int `json:"x" yaml:"x"`
	Y      int `json:"y" yaml:"y"`
	Width  int `json:"width" yaml:"width"`
	Height int `json:"height" yaml:"height"`
}

// FileOutputConfig is the on-disk output_config shape. Monochrome uses a pointer
// so omitted keys default to true (match legacy eval stubs); explicit false is kept.
type FileOutputConfig struct {
	CanvasWidth  int       `json:"canvas_width" yaml:"canvas_width"`
	CanvasHeight int       `json:"canvas_height" yaml:"canvas_height"`
	Monochrome   *bool     `json:"monochrome" yaml:"monochrome"`
	PrintArea    PrintArea `json:"print_area" yaml:"print_area"`
}

// FileDefinition is the on-disk YAML/JSON shape (no status/version/id).
type FileDefinition struct {
	Slug                 string             `json:"slug" yaml:"slug"`
	Title                map[string]string  `json:"title" yaml:"title"`
	Genre                string             `json:"genre" yaml:"genre"`
	StyleCategory        string             `json:"style_category" yaml:"style_category"`
	PromptInstructions   PromptInstructions `json:"prompt_instructions" yaml:"prompt_instructions"`
	ModelParameters      ModelParameters    `json:"model_parameters" yaml:"model_parameters"`
	PhotoRequirements    PhotoRequirements  `json:"photo_requirements" yaml:"photo_requirements"`
	TextFields           TextFields         `json:"text_fields" yaml:"text_fields"`
	OutputConfig         FileOutputConfig   `json:"output_config" yaml:"output_config"`
	ReferencePatternPath string             `json:"reference_pattern_path,omitempty" yaml:"reference_pattern_path,omitempty"`
	ThumbnailPath        string             `json:"thumbnail_path,omitempty" yaml:"thumbnail_path,omitempty"`
}

// ToTemplate builds an unsaved Template from a file definition.
func (d FileDefinition) ToTemplate() Template {
	mono := true
	if d.OutputConfig.Monochrome != nil {
		mono = *d.OutputConfig.Monochrome
	}
	t := Template{
		Slug:               strings.TrimSpace(d.Slug),
		Title:              trimTitle(d.Title),
		Genre:              strings.TrimSpace(d.Genre),
		StyleCategory:      strings.TrimSpace(d.StyleCategory),
		PromptInstructions: d.PromptInstructions,
		ModelParameters:    d.ModelParameters,
		PhotoRequirements:  d.PhotoRequirements,
		TextFields:         d.TextFields,
		OutputConfig: OutputConfig{
			CanvasWidth:  d.OutputConfig.CanvasWidth,
			CanvasHeight: d.OutputConfig.CanvasHeight,
			Monochrome:   mono,
			PrintArea:    d.OutputConfig.PrintArea,
		},
		ReferencePatternPath: strings.TrimSpace(d.ReferencePatternPath),
		ThumbnailPath:        strings.TrimSpace(d.ThumbnailPath),
		Status:               TemplateDraft,
	}
	t.TextFields.Editable = normalizeEditable(d.TextFields.Editable)
	t.NormalizeTextKeys()
	t.NormalizeForHash()
	return t
}

// normalizeEditable copies the file's fields, trims options, and defaults bottom_title max_length.
func normalizeEditable(in []EditableText) []EditableText {
	if in == nil {
		return nil
	}
	out := make([]EditableText, len(in))
	for i, e := range in {
		e.Role = strings.TrimSpace(e.Role)
		if e.Options != nil {
			opts := make([]string, len(e.Options))
			for j, o := range e.Options {
				opts[j] = strings.TrimSpace(o)
			}
			e.Options = opts
		}
		if e.Role == RoleBottomTitle && e.MaxLength == 0 {
			e.MaxLength = DefaultBottomTitleMaxLength
		}
		out[i] = e
	}
	return out
}

func trimTitle(in map[string]string) map[string]string {
	if in == nil {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	return out
}

// NormalizeForHash ensures nil slices become empty so omitted vs [] hash identically.
func (t *Template) NormalizeForHash() {
	if t.TextFields.Editable == nil {
		t.TextFields.Editable = []EditableText{}
	}
	for i := range t.TextFields.Editable {
		if t.TextFields.Editable[i].Options == nil {
			t.TextFields.Editable[i].Options = []string{}
		}
	}
	if t.TextFields.Fixed == nil {
		t.TextFields.Fixed = []FixedText{}
	}
	if t.Title == nil {
		t.Title = map[string]string{}
	}
}

// NormalizeTextKeys trims editable/fixed keys so Validate and persistence agree.
func (t *Template) NormalizeTextKeys() {
	for i := range t.TextFields.Editable {
		t.TextFields.Editable[i].Key = strings.TrimSpace(t.TextFields.Editable[i].Key)
	}
	for i := range t.TextFields.Fixed {
		t.TextFields.Fixed[i].Key = strings.TrimSpace(t.TextFields.Fixed[i].Key)
	}
}

// Validate checks domain invariants for a template definition (status optional).
func (t Template) Validate() error {
	if !slugRE.MatchString(t.Slug) {
		return fmt.Errorf("template: invalid slug %q (want lowercase kebab-case)", t.Slug)
	}
	if err := validateTitle(t.Title); err != nil {
		return err
	}
	if strings.TrimSpace(t.Genre) == "" {
		return fmt.Errorf("template: genre required")
	}
	if strings.TrimSpace(t.StyleCategory) == "" {
		return fmt.Errorf("template: style_category required")
	}
	if strings.TrimSpace(t.PromptInstructions.Text) != "" {
		return fmt.Errorf("template: prompt_instructions.text is the old format; use white and black")
	}
	if strings.TrimSpace(t.PromptInstructions.White) == "" {
		return fmt.Errorf("template: prompt_instructions.white required")
	}
	if strings.TrimSpace(t.PromptInstructions.Black) == "" {
		return fmt.Errorf("template: prompt_instructions.black required")
	}
	if strings.TrimSpace(t.PromptInstructions.PromptVersion) == "" {
		return fmt.Errorf("template: prompt_instructions.prompt_version required")
	}
	if strings.TrimSpace(t.ModelParameters.Model) == "" {
		return fmt.Errorf("template: model_parameters.model required")
	}
	if _, ok := AllowedPoses[t.PhotoRequirements.Pose]; !ok {
		return fmt.Errorf("template: unknown photo pose %q", t.PhotoRequirements.Pose)
	}
	if t.OutputConfig.CanvasWidth <= 0 || t.OutputConfig.CanvasHeight <= 0 {
		return fmt.Errorf("template: output_config canvas dimensions required")
	}
	if t.OutputConfig.CanvasWidth > MaxCanvasDimension || t.OutputConfig.CanvasHeight > MaxCanvasDimension {
		return fmt.Errorf("template: output_config canvas exceeds max %d", MaxCanvasDimension)
	}
	w, h := t.ModelParameters.Width, t.ModelParameters.Height
	cw, ch := t.OutputConfig.CanvasWidth, t.OutputConfig.CanvasHeight
	switch {
	case w == 0 && h == 0:
		// Omitted: adapters/eval request at output_config canvas size.
	case w > 0 && h > 0:
		if w > MaxCanvasDimension || h > MaxCanvasDimension {
			return fmt.Errorf("template: model_parameters width/height must be <= %d (got %dx%d)", MaxCanvasDimension, w, h)
		}
		if w != cw || h != ch {
			return fmt.Errorf("template: model_parameters width/height must match output_config canvas (got %dx%d, canvas %dx%d)", w, h, cw, ch)
		}
	default:
		return fmt.Errorf("template: model_parameters width and height must both be set or both omitted (got %dx%d)", w, h)
	}
	pa := t.OutputConfig.PrintArea
	if pa.Width <= 0 || pa.Height <= 0 {
		return fmt.Errorf("template: print_area width/height required")
	}
	if pa.X < 0 || pa.Y < 0 || pa.X+pa.Width > t.OutputConfig.CanvasWidth || pa.Y+pa.Height > t.OutputConfig.CanvasHeight {
		return fmt.Errorf("template: print_area outside canvas")
	}
	seenKeys := map[string]struct{}{}
	roles := map[string]int{}
	for _, e := range t.TextFields.Editable {
		// Keys must already be trimmed (NormalizeTextKeys); reject padded leftovers.
		if e.Key != strings.TrimSpace(e.Key) {
			return fmt.Errorf("template: editable key %q has surrounding whitespace (normalize before Validate)", e.Key)
		}
		key := e.Key
		if key == "" {
			return fmt.Errorf("template: editable text key required")
		}
		if _, dup := seenKeys[key]; dup {
			return fmt.Errorf("template: duplicate editable key %q", key)
		}
		seenKeys[key] = struct{}{}
		if e.MaxLength <= 0 {
			return fmt.Errorf("template: editable %q max_length must be positive", key)
		}
		if _, ok := AllowedCharsets[e.AllowedCharset]; !ok {
			return fmt.Errorf("template: editable %q unknown allowed_charset %q", key, e.AllowedCharset)
		}
		switch e.Role {
		case RoleTopName, RoleBottomTitle:
			roles[e.Role]++
		case "":
			return fmt.Errorf("template: editable %q role required (top_name or bottom_title)", e.Key)
		default:
			return fmt.Errorf("template: editable %q unknown role %q (want top_name or bottom_title)", e.Key, e.Role)
		}
	}
	if roles[RoleTopName] != 1 {
		return fmt.Errorf("template: editable text_fields need exactly one top_name (dog_name), got %d", roles[RoleTopName])
	}
	if roles[RoleBottomTitle] != 1 {
		return fmt.Errorf("template: editable text_fields need exactly one bottom_title, got %d", roles[RoleBottomTitle])
	}
	for _, e := range t.TextFields.Editable {
		if err := validateEditableRole(e); err != nil {
			return err
		}
	}
	for _, f := range t.TextFields.Fixed {
		if f.Key != strings.TrimSpace(f.Key) {
			return fmt.Errorf("template: fixed key %q has surrounding whitespace (normalize before Validate)", f.Key)
		}
		if f.Key == "" || f.Value == "" {
			return fmt.Errorf("template: fixed text key and value required")
		}
		if _, overlap := seenKeys[f.Key]; overlap {
			return fmt.Errorf("template: fixed key %q overlaps editable", f.Key)
		}
		seenKeys[f.Key] = struct{}{}
	}
	if t.Status != "" {
		switch t.Status {
		case TemplateDraft, TemplatePublished, TemplateRetired:
		default:
			return fmt.Errorf("template: invalid status %q", t.Status)
		}
	}
	return nil
}

// MaxTitleLength caps each display title, in characters.
const MaxTitleLength = 60

var titleLangRE = regexp.MustCompile(`^[a-z]{2,3}$`)

func validateTitle(title map[string]string) error {
	if strings.TrimSpace(title["pl"]) == "" {
		return fmt.Errorf("template: title.pl required")
	}
	for lang, text := range title {
		if !titleLangRE.MatchString(lang) {
			return fmt.Errorf("template: title language %q (want 2-3 lowercase letters)", lang)
		}
		text = strings.TrimSpace(text)
		if text == "" {
			return fmt.Errorf("template: title.%s must not be empty", lang)
		}
		if utf8.RuneCountInString(text) > MaxTitleLength {
			return fmt.Errorf("template: title.%s longer than %d characters", lang, MaxTitleLength)
		}
	}
	return nil
}

// hashPayload is the canonical subset hashed for content_hash (excludes id/status/version/timestamps/asset ids).
type hashPayload struct {
	Slug                 string             `json:"slug"`
	Title                map[string]string  `json:"title"`
	Genre                string             `json:"genre"`
	StyleCategory        string             `json:"style_category"`
	PromptInstructions   PromptInstructions `json:"prompt_instructions"`
	ModelParameters      ModelParameters    `json:"model_parameters"`
	PhotoRequirements    PhotoRequirements  `json:"photo_requirements"`
	TextFields           TextFields         `json:"text_fields"`
	OutputConfig         OutputConfig       `json:"output_config"`
	ReferencePatternPath string             `json:"reference_pattern_path"`
	ThumbnailPath        string             `json:"thumbnail_path"`
}

// ContentHashDigest returns a stable SHA-256 hex digest of the definition body.
func (t Template) ContentHashDigest() (string, error) {
	t.NormalizeForHash()
	payload := hashPayload{
		Slug:                 t.Slug,
		Title:                t.Title,
		Genre:                t.Genre,
		StyleCategory:        t.StyleCategory,
		PromptInstructions:   t.PromptInstructions,
		ModelParameters:      t.ModelParameters,
		PhotoRequirements:    t.PhotoRequirements,
		TextFields:           t.TextFields,
		OutputConfig:         t.OutputConfig,
		ReferencePatternPath: t.ReferencePatternPath,
		ThumbnailPath:        t.ThumbnailPath,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("template: hash marshal: %w", err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

// GenerationWidthHeight returns the request size for eval/adapters: model WxH when
// set, otherwise output_config canvas (so generate and G3 Validate stay coupled).
func (t Template) GenerationWidthHeight() (width, height int, seed int64) {
	w, h := t.ModelParameters.Width, t.ModelParameters.Height
	if w == 0 && h == 0 {
		return t.OutputConfig.CanvasWidth, t.OutputConfig.CanvasHeight, t.ModelParameters.Seed
	}
	return w, h, t.ModelParameters.Seed
}

// validateEditableRole checks one editable field against its role (G2b).
func validateEditableRole(e EditableText) error {
	switch e.Role {
	case RoleTopName:
		if e.Key != "dog_name" {
			return fmt.Errorf("template: top_name field key must be dog_name (got %q)", e.Key)
		}
		if len(e.Options) > 0 {
			return fmt.Errorf("template: top_name takes no options")
		}
		if e.AllowCustom {
			return fmt.Errorf("template: top_name takes no allow_custom")
		}
		if e.MaxLength > MaxDogNameLength {
			return fmt.Errorf("template: top_name max_length must be 1-%d (got %d)", MaxDogNameLength, e.MaxLength)
		}
		return nil
	default: // RoleBottomTitle; Validate has already refused other roles
		return validateBottomTitle(e)
	}
}

func validateBottomTitle(e EditableText) error {
	if e.Key != "bottom_title" {
		return fmt.Errorf("template: bottom_title field key must be bottom_title (got %q)", e.Key)
	}
	if e.MaxLength < 1 || e.MaxLength > MaxBottomTitleLength {
		return fmt.Errorf("template: bottom_title max_length must be 1-%d (got %d)", MaxBottomTitleLength, e.MaxLength)
	}
	if len(e.Options) > MaxBottomTitleOptions {
		return fmt.Errorf("template: bottom_title has at most %d options (got %d)", MaxBottomTitleOptions, len(e.Options))
	}
	if !e.AllowCustom && len(e.Options) == 0 {
		return fmt.Errorf("template: bottom_title needs at least one option when allow_custom is false")
	}
	seen := make(map[string]struct{}, len(e.Options))
	for i, o := range e.Options {
		n := i + 1
		if strings.TrimSpace(o) == "" {
			return fmt.Errorf("template: bottom_title option %d is empty", n)
		}
		if o != strings.TrimSpace(o) {
			return fmt.Errorf("template: bottom_title option %d has surrounding whitespace", n)
		}
		if utf8.RuneCountInString(o) > e.MaxLength {
			return fmt.Errorf("template: bottom_title option %d longer than %d characters", n, e.MaxLength)
		}
		if err := ValidateTextCharset(o, e.AllowedCharset); err != nil {
			return fmt.Errorf("template: bottom_title option %d: %v", n, err)
		}
		if _, dup := seen[o]; dup {
			return fmt.Errorf("template: bottom_title duplicate option %q", o)
		}
		seen[o] = struct{}{}
	}
	return nil
}
