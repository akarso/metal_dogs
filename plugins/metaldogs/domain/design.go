package domain

import (
	"fmt"
	"strings"
	"time"
	"unicode"
)

// Design status values (ADR-0006).
const (
	DesignDraft            = "draft"
	DesignGenerating       = "generating"
	DesignGenerationFailed = "generation_failed"
	DesignPreviewReady     = "preview_ready"
	DesignApproved         = "approved"
	DesignOrdered          = "ordered"
	DesignExpired          = "expired"
)

// DesignStatuses is the golden list for docs/tests (ADR-0006).
var DesignStatuses = []string{
	DesignDraft,
	DesignGenerating,
	DesignGenerationFailed,
	DesignPreviewReady,
	DesignApproved,
	DesignOrdered,
	DesignExpired,
}

// DesignRetentionUnordered is how long never-ordered designs remain (domain-model).
const DesignRetentionUnordered = 30 * 24 * time.Hour

// SourceAttachedRetention is how long a design-attached source photo is kept from last activity.
const SourceAttachedRetention = 7 * 24 * time.Hour

// Design is the customer customizer aggregate.
type Design struct {
	ID                 string
	TemplateID         string
	TemplateVersion    int
	Status             string
	Texts              map[string]string
	TeeColour          string // TeeBlack / TeeWhite; "" until chosen (C8)
	SourceAssetID      string
	OwnerTokenHash     []byte // SHA-256 of owner_token; never expose
	CustomerID         string
	GenerationAttempts int
	LatestJobID        string
	ApprovedVersionID  string
	CreatedAt          time.Time
	UpdatedAt          time.Time
	ExpiresAt          time.Time
}

// ErrInvalidTransition is returned for illegal design status commands.
type ErrInvalidTransition struct {
	From, Command string
}

func (e *ErrInvalidTransition) Error() string {
	return fmt.Sprintf("invalid_transition: cannot %s from %s", e.Command, e.From)
}

// Reasons a design text is refused (C8); clients show a message per reason.
const (
	TextReasonMissing     = "missing"
	TextReasonTooLong     = "too_long"
	TextReasonCharset     = "charset"
	TextReasonBlockedWord = "blocked_word"
	TextReasonNotAnOption = "not_an_option"
	TextReasonUnknownKey  = "unknown_key"
	TextReasonFixedKey    = "fixed_key"
)

// ErrInvalidTexts classifies customer text validation failures: which field and why.
// Message is for logs and tests; it never contains a blocked word.
type ErrInvalidTexts struct {
	Field   string
	Reason  string
	Message string
}

func (e *ErrInvalidTexts) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return "invalid_texts"
}

// EditableForPatch reports whether UpdateTexts / ReplacePhoto are allowed.
func (d Design) EditableForPatch() bool {
	switch d.Status {
	case DesignDraft, DesignGenerationFailed, DesignPreviewReady:
		return true
	default:
		return false
	}
}

// AssertEditable returns ErrInvalidTransition when PATCH is not allowed.
func (d Design) AssertEditable(command string) error {
	if d.EditableForPatch() {
		return nil
	}
	return &ErrInvalidTransition{From: d.Status, Command: command}
}

// ApplyTexts updates texts while staying in an editable status (preview/failed → draft).
func (d *Design) ApplyTexts(texts map[string]string, at time.Time) error {
	if err := d.AssertEditable("UpdateTexts"); err != nil {
		return err
	}
	d.Texts = texts
	if d.Status == DesignPreviewReady || d.Status == DesignGenerationFailed {
		d.Status = DesignDraft
	}
	d.UpdatedAt = at.UTC()
	return nil
}

// ApplyPhoto replaces the source asset while staying editable (preview/failed → draft).
func (d *Design) ApplyPhoto(assetID string, at time.Time) error {
	if err := d.AssertEditable("ReplacePhoto"); err != nil {
		return err
	}
	if strings.TrimSpace(assetID) == "" {
		return fmt.Errorf("source asset id required")
	}
	d.SourceAssetID = assetID
	if d.Status == DesignPreviewReady || d.Status == DesignGenerationFailed {
		d.Status = DesignDraft
	}
	d.UpdatedAt = at.UTC()
	return nil
}

// CanRequestGeneration reports whether RequestGeneration is allowed from this status.
func (d Design) CanRequestGeneration() bool {
	switch d.Status {
	case DesignDraft, DesignGenerationFailed, DesignPreviewReady:
		return true
	default:
		return false
	}
}

// RequestGeneration moves draft/failed/preview → generating, bumps attempts, sets latest job.
// maxAttempts is the inclusive ceiling on GenerationAttempts after this request (default 3).
func (d *Design) RequestGeneration(jobID string, maxAttempts int, at time.Time) error {
	if !d.CanRequestGeneration() {
		return &ErrInvalidTransition{From: d.Status, Command: "RequestGeneration"}
	}
	if strings.TrimSpace(jobID) == "" {
		return fmt.Errorf("job id required")
	}
	maxAttempts = NormalizeMaxAttempts(maxAttempts)
	if d.GenerationAttempts >= maxAttempts {
		return &ErrLimitReached{Attempts: d.GenerationAttempts, Max: maxAttempts}
	}
	d.GenerationAttempts++
	d.LatestJobID = jobID
	d.Status = DesignGenerating
	d.UpdatedAt = at.UTC()
	d.ExpiresAt = at.UTC().Add(DesignRetentionUnordered)
	return nil
}

// MarkPreviewReady transitions generating → preview_ready after a successful job.
func (d *Design) MarkPreviewReady(at time.Time) error {
	if d.Status != DesignGenerating {
		return &ErrInvalidTransition{From: d.Status, Command: "MarkPreviewReady"}
	}
	d.Status = DesignPreviewReady
	d.UpdatedAt = at.UTC()
	return nil
}

// MarkGenerationFailed transitions generating → generation_failed after a terminal job failure.
func (d *Design) MarkGenerationFailed(at time.Time) error {
	if d.Status != DesignGenerating {
		return &ErrInvalidTransition{From: d.Status, Command: "MarkGenerationFailed"}
	}
	d.Status = DesignGenerationFailed
	d.UpdatedAt = at.UTC()
	return nil
}

// Approve freezes preview_ready → approved with the given DesignVersion id.
func (d *Design) Approve(versionID string, at time.Time) error {
	if d.Status != DesignPreviewReady {
		return &ErrInvalidTransition{From: d.Status, Command: "Approve"}
	}
	versionID = strings.TrimSpace(versionID)
	if versionID == "" {
		return fmt.Errorf("version id required")
	}
	now := at.UTC()
	d.Status = DesignApproved
	d.ApprovedVersionID = versionID
	d.UpdatedAt = now
	d.ExpiresAt = now.Add(DesignRetentionUnordered)
	return nil
}

// MarkOrdered moves approved → ordered. Already ordered is a no-op.
func (d *Design) MarkOrdered(at time.Time) error {
	switch d.Status {
	case DesignApproved:
		d.Status = DesignOrdered
		d.UpdatedAt = at.UTC()
		return nil
	case DesignOrdered:
		return nil
	default:
		return &ErrInvalidTransition{From: d.Status, Command: "MarkOrdered"}
	}
}

// CloneDraft returns a new draft design copied from an approved (or ordered) design.
// Caller supplies new id, source asset id, and owner token hash.
func (d Design) CloneDraft(newID, newSourceAssetID string, ownerTokenHash []byte, at time.Time) (Design, error) {
	switch d.Status {
	case DesignApproved, DesignOrdered:
		// ok
	default:
		return Design{}, &ErrInvalidTransition{From: d.Status, Command: "Clone"}
	}
	newID = strings.TrimSpace(newID)
	newSourceAssetID = strings.TrimSpace(newSourceAssetID)
	if newID == "" || newSourceAssetID == "" {
		return Design{}, fmt.Errorf("clone: new id and source asset id required")
	}
	if len(ownerTokenHash) == 0 {
		return Design{}, fmt.Errorf("clone: owner token hash required")
	}
	now := at.UTC()
	texts := make(map[string]string, len(d.Texts))
	for k, v := range d.Texts {
		texts[k] = v
	}
	hash := append([]byte(nil), ownerTokenHash...)
	return Design{
		ID:              newID,
		TemplateID:      d.TemplateID,
		TemplateVersion: d.TemplateVersion,
		Status:          DesignDraft,
		Texts:           texts,
		TeeColour:       d.TeeColour,
		SourceAssetID:   newSourceAssetID,
		OwnerTokenHash:  hash,
		CustomerID:      d.CustomerID,
		CreatedAt:       now,
		UpdatedAt:       now,
		ExpiresAt:       now.Add(DesignRetentionUnordered),
	}, nil
}

// TextFieldSpec describes one editable template field for runtime validation.
type TextFieldSpec struct {
	Key            string
	Role           string
	MaxLength      int
	AllowedCharset string
	Options        []string
	AllowCustom    bool
}

func invalidText(field, reason, format string, args ...any) error {
	return &ErrInvalidTexts{Field: field, Reason: reason, Message: fmt.Sprintf(format, args...)}
}

// ValidateDesignTexts checks customer input against editable specs and merges fixed copy.
// Every value is normalised (NormalizeText). A bottom_title that matches an option (case
// and spacing ignored) is stored as the option is written; other text is custom text and
// must fit max_length, the charset and policy. Options are exempt from policy.
func ValidateDesignTexts(editable []TextFieldSpec, fixed map[string]string, input map[string]string, policy TextPolicy) (map[string]string, error) {
	if input == nil {
		input = map[string]string{}
	}
	allowed := make(map[string]TextFieldSpec, len(editable))
	for _, e := range editable {
		key := strings.TrimSpace(e.Key)
		if key == "" {
			continue
		}
		e.Key = key
		allowed[key] = e
	}
	trimmed := make(map[string]string, len(input))
	for k, v := range input {
		key := strings.TrimSpace(k)
		if _, ok := allowed[key]; !ok {
			// fixed keys must not be client-supplied either
			if _, isFixed := fixed[key]; isFixed {
				return nil, invalidText(key, TextReasonFixedKey, "text key %q is fixed", key)
			}
			// Field stays empty: the key is the client's, not the template's, and is not echoed
			// in the body. Message (logs only) keeps a short quoted copy for debugging.
			return nil, invalidText("", TextReasonUnknownKey, "unknown text key %.32q", key)
		}
		trimmed[key] = v
	}
	for key := range allowed {
		if _, isFixed := fixed[key]; isFixed {
			return nil, invalidText(key, TextReasonFixedKey, "text key %q is both editable and fixed", key)
		}
	}
	out := make(map[string]string, len(allowed)+len(fixed))
	for key, spec := range allowed {
		raw, ok := trimmed[key]
		if !ok {
			return nil, invalidText(key, TextReasonMissing, "missing text key %q", key)
		}
		val, err := validateOneText(spec, NormalizeText(raw), policy)
		if err != nil {
			return nil, err
		}
		out[key] = val
	}
	for k, v := range fixed {
		out[strings.TrimSpace(k)] = v
	}
	return out, nil
}

func validateOneText(spec TextFieldSpec, val string, policy TextPolicy) (string, error) {
	key := spec.Key
	if val == "" {
		return "", invalidText(key, TextReasonMissing, "text key %q is empty", key)
	}
	for _, o := range spec.Options {
		if strings.EqualFold(NormalizeText(o), val) {
			return o, nil // the owner's words, printed as written
		}
	}
	if spec.Role == RoleBottomTitle && !spec.AllowCustom {
		return "", invalidText(key, TextReasonNotAnOption, "text key %q must be one of the template's titles", key)
	}
	if spec.MaxLength > 0 && len([]rune(val)) > spec.MaxLength {
		return "", invalidText(key, TextReasonTooLong, "text key %q exceeds max length %d", key, spec.MaxLength)
	}
	if err := validateCharset(val, spec.AllowedCharset); err != nil {
		return "", invalidText(key, TextReasonCharset, "text key %q: %v", key, err)
	}
	if policy.BlockedWordIn(val) {
		return "", invalidText(key, TextReasonBlockedWord, "text key %q contains a blocked word", key)
	}
	return val, nil
}

// ValidateTextCharset reports whether s uses only the runes charset allows (templates check
// bottom_title options with it; designs check customer text).
func ValidateTextCharset(s, charset string) error { return validateCharset(s, charset) }

func validateCharset(s, charset string) error {
	charset = strings.TrimSpace(charset)
	for _, r := range s {
		if unicode.IsControl(r) {
			return fmt.Errorf("control characters not allowed")
		}
		switch charset {
		case "ascii":
			if !isASCIINameRune(r) {
				return fmt.Errorf("charset ascii rejected rune %q", r)
			}
		case "latin":
			if !isLatinNameRune(r) {
				return fmt.Errorf("charset latin rejected rune %q", r)
			}
		case "latin_polish", "":
			if !isLatinPolishNameRune(r) {
				return fmt.Errorf("charset latin_polish rejected rune %q", r)
			}
		default:
			return fmt.Errorf("unknown charset %q", charset)
		}
	}
	return nil
}

func isASCIINameRune(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
		(r >= '0' && r <= '9') || r == ' ' || r == '-'
}

func isLatinNameRune(r rune) bool {
	if isASCIINameRune(r) {
		return true
	}
	// Exclude Polish-only letters so charset "latin" is stricter than "latin_polish".
	// ó stays in latin (shared with other Western European names).
	if _, polishOnly := polishOnlyRunes[r]; polishOnly {
		return false
	}
	return isPrintableLatinLetter(r)
}

// isPrintableLatinLetter is a letter from Latin-1 Supplement or Latin Extended-A: the
// accented letters of European names that a print font has. Wider unicode.Latin (small
// capitals, hooked letters, fullwidth forms) is refused: it looks like plain letters and
// would get past the blocked-words check (C8 review).
func isPrintableLatinLetter(r rune) bool {
	switch {
	case r >= 0x00C0 && r <= 0x00FF:
		return r != 0x00D7 && r != 0x00F7 // × ÷
	case r >= 0x0100 && r <= 0x017F:
		// ĸ ŉ ſ, and Ŀ ŀ: they decompose to l + middle dot, which would split a word.
		return r != 0x0138 && r != 0x0149 && r != 0x017F && r != 0x013F && r != 0x0140
	default:
		return false
	}
}

// polishOnlyRunes are Polish diacritics beyond generic Western European Latin (ó).
var polishOnlyRunes = map[rune]struct{}{
	'ą': {}, 'ć': {}, 'ę': {}, 'ł': {}, 'ń': {}, 'ś': {}, 'ź': {}, 'ż': {},
	'Ą': {}, 'Ć': {}, 'Ę': {}, 'Ł': {}, 'Ń': {}, 'Ś': {}, 'Ź': {}, 'Ż': {},
}

func isLatinPolishNameRune(r rune) bool {
	if isLatinNameRune(r) {
		return true
	}
	_, ok := polishOnlyRunes[r]
	return ok
}
