package application

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/akarso/shopanda/plugins/metaldogs/domain"
	"github.com/akarso/shopanda/plugins/metaldogs/ports"
)

// Generate error codes (HTTP-mapped).
const (
	GenerateErrUnavailable       = "unavailable"
	GenerateErrNotFound          = "not_found"
	GenerateErrBadRequest        = "bad_request"
	GenerateErrInvalidTransition = "invalid_transition"
	GenerateErrConflict          = "conflict"
	GenerateErrLimitReached      = "limit_reached"
	GenerateErrCooldown          = "cooldown"
	GenerateErrUploadUnavailable = "upload_unavailable"
	// GenerateErrInvalidTexts: stored texts no longer pass the pinned template's rules (C8).
	GenerateErrInvalidTexts     = "invalid_texts"
	GenerateErrInvalidTeeColour = "invalid_tee_colour"
	// GenerateErrTemplateUnavailable: the design's pinned template row is missing.
	GenerateErrTemplateUnavailable = "template_unavailable"
)

// GenerateError is a classified generate failure for HTTP mapping.
type GenerateError struct {
	Code       string
	Message    string
	Field      string // invalid_texts: which text
	Reason     string // invalid_texts: domain.TextReason*
	JobID      string // set on conflict when an active/prior job exists
	DesignID   string
	RetryAfter int   // seconds; set for cooldown / limit hints
	Cause      error // optional wrapped infra cause (logged; not serialized)
}

func (e *GenerateError) Error() string {
	msg := e.Message
	if msg == "" {
		msg = e.Code
	}
	if e.Cause != nil {
		return fmt.Sprintf("%s: %v", msg, e.Cause)
	}
	return msg
}

func (e *GenerateError) Unwrap() error { return e.Cause }

// JobView is the customer-facing generation job projection.
type JobView struct {
	ID             string
	DesignID       string
	Status         string
	Attempt        int
	ErrorCode      string
	TerminalReason string
	RetryAfter     int
}

// GenerateService coordinates POST generate + GET job polling.
type GenerateService struct {
	Designs     ports.DesignRepository
	Jobs        ports.GenerationJobRepository
	Assets      ports.AssetRepository
	IDs         ports.IDGenerator
	Clock       ports.Clock
	Enqueue     ports.GenerationEnqueue
	Provider    string
	MaxAttempts int
	// Cooldown is the minimum gap between distinct generation attempts (C7). 0 → default.
	Cooldown time.Duration
	// Templates resolves the design's pinned template for the text re-check (C8).
	Templates *TemplateCatalog
	// TextPolicy is the blocked-words list (zero value: starter list).
	TextPolicy domain.TextPolicy
}

func (s *GenerateService) depsReady() bool {
	return s != nil && s.Designs != nil && s.Jobs != nil && s.Assets != nil &&
		s.IDs != nil && s.Clock != nil && s.Enqueue != nil && s.Templates != nil
}

// enqueueDetached schedules the sync job without tying success to the HTTP request lifetime,
// while preserving request_id / correlation from the inbound request context.
func (s *GenerateService) enqueueDetached(parent context.Context, generationJobID, designID string) error {
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), 15*time.Second)
	defer cancel()
	return s.Enqueue(ctx, generationJobID, designID)
}

// ensureEnqueued re-Enqueues while the product job still needs a delivery.
// Re-reads the job so a concurrent ClaimForWork is not mistaken for still-queued.
// Running re-enqueues only when the DB lease on started_at has expired.
func (s *GenerateService) ensureEnqueued(ctx context.Context, j domain.GenerationJob) error {
	fresh, ok, err := s.Jobs.GetByID(ctx, j.ID)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	switch fresh.Status {
	case domain.JobQueued:
		return s.enqueueDetached(ctx, fresh.ID, fresh.DesignID)
	case domain.JobRunning:
		expired, err := s.Jobs.ClaimLeaseExpired(ctx, fresh.ID, domain.DefaultClaimLease)
		if err != nil {
			return err
		}
		if !expired {
			return nil
		}
		return s.enqueueDetached(ctx, fresh.ID, fresh.DesignID)
	default:
		return nil
	}
}

// RequestGenerate creates a GenerationJob and enqueues the sync worker.
func (s *GenerateService) RequestGenerate(ctx context.Context, designID, bearerToken, idempotencyKey, correlationID string) (JobView, error) {
	if !s.depsReady() {
		return JobView{}, &GenerateError{Code: GenerateErrUnavailable, Message: "generate deps missing"}
	}
	key := strings.TrimSpace(idempotencyKey)
	if key == "" || utf8.RuneCountInString(key) > 255 {
		return JobView{}, &GenerateError{Code: GenerateErrBadRequest, Message: "Idempotency-Key required (1-255)"}
	}
	designID = strings.TrimSpace(designID)
	bearerToken = strings.TrimSpace(bearerToken)
	now := s.Clock.Now().UTC()
	if designID == "" || bearerToken == "" {
		return JobView{}, &GenerateError{Code: GenerateErrNotFound, Message: "not found"}
	}

	d, ok, err := s.Designs.GetByID(ctx, designID)
	if err != nil {
		return JobView{}, fmt.Errorf("generate: get design: %w", err)
	}
	if !ok || !OwnerTokenMatches(bearerToken, d.OwnerTokenHash) {
		return JobView{}, &GenerateError{Code: GenerateErrNotFound, Message: "not found"}
	}
	if !d.ExpiresAt.After(now) || d.Status == domain.DesignExpired {
		return JobView{}, &GenerateError{Code: GenerateErrNotFound, Message: "not found"}
	}

	// Preflight source before creating a job.
	source, ok, err := s.Assets.GetByID(ctx, d.SourceAssetID)
	if err != nil {
		return JobView{}, fmt.Errorf("generate: source: %w", err)
	}
	if !ok || source.Type != domain.AssetTypeSource || source.StorageKey == "" {
		return JobView{}, &GenerateError{Code: GenerateErrUploadUnavailable, Message: "source missing"}
	}

	textsDigest := domain.TextsDigestFor(d.Texts)
	// Replay compares ink before the new checks run: no tee colour reads as white ink there,
	// like a job written before C8. The checks below refuse a missing colour for new jobs.
	ink, err := domain.InkForStoredTee(d.TeeColour)
	if err != nil {
		return JobView{}, fmt.Errorf("generate: stored tee colour: %w", err)
	}

	// Idempotent replay (scoped to source + template version + texts).
	if existing, found, err := s.Jobs.GetByIdempotency(ctx, designID, key); err != nil {
		return JobView{}, fmt.Errorf("generate: idempotency lookup: %w", err)
	} else if found {
		if !existing.InputMatches(d.SourceAssetID, d.TemplateVersion, textsDigest, ink) {
			return JobView{}, &GenerateError{
				Code: GenerateErrConflict, Message: "idempotency key reused with different inputs",
				JobID: existing.ID, DesignID: designID,
			}
		}
		if err := s.ensureEnqueued(ctx, existing); err != nil {
			return JobView{}, &GenerateError{Code: GenerateErrUnavailable, Message: "enqueue failed", JobID: existing.ID, DesignID: designID}
		}
		return toJobView(existing), nil
	}

	maxAttempts := domain.NormalizeMaxAttempts(s.MaxAttempts)
	provider := strings.TrimSpace(s.Provider)
	if provider == "" {
		provider = "fake"
	}

	// Transition before cooldown so an in-flight generate stays 409, not 429.
	if !d.CanRequestGeneration() {
		if active, found, lookupErr := s.Jobs.GetActiveByDesign(ctx, designID); lookupErr == nil && found {
			return JobView{}, &GenerateError{
				Code: GenerateErrInvalidTransition, Message: (&domain.ErrInvalidTransition{From: d.Status, Command: "RequestGeneration"}).Error(),
				JobID: active.ID, DesignID: designID,
			}
		}
		return JobView{}, &GenerateError{
			Code:     GenerateErrInvalidTransition,
			Message:  (&domain.ErrInvalidTransition{From: d.Status, Command: "RequestGeneration"}).Error(),
			DesignID: designID,
		}
	}
	// Input errors before the budget: tell the customer what to fix before telling them to wait.
	if err := s.checkStoredInputs(ctx, d); err != nil {
		return JobView{}, err
	}
	// Hard cap before cooldown so a spent budget is never advertised as "retry later".
	if d.GenerationAttempts >= maxAttempts {
		return JobView{}, &GenerateError{Code: GenerateErrLimitReached, Message: (&domain.ErrLimitReached{Attempts: d.GenerationAttempts, Max: maxAttempts}).Error(), DesignID: designID}
	}
	if err := s.checkCooldown(ctx, d, now); err != nil {
		return JobView{}, err
	}

	expectedAttempts := d.GenerationAttempts
	expectedLatestJobID := d.LatestJobID
	jobID := s.IDs.New()
	if err := d.RequestGeneration(jobID, maxAttempts, now); err != nil {
		var lim *domain.ErrLimitReached
		if errors.As(err, &lim) {
			return JobView{}, &GenerateError{Code: GenerateErrLimitReached, Message: lim.Error(), DesignID: designID}
		}
		var it *domain.ErrInvalidTransition
		if errors.As(err, &it) {
			if active, found, lookupErr := s.Jobs.GetActiveByDesign(ctx, designID); lookupErr == nil && found {
				return JobView{}, &GenerateError{
					Code: GenerateErrInvalidTransition, Message: it.Error(),
					JobID: active.ID, DesignID: designID,
				}
			}
			return JobView{}, &GenerateError{Code: GenerateErrInvalidTransition, Message: it.Error(), DesignID: designID}
		}
		return JobView{}, err
	}

	job := domain.NewQueuedJob(jobID, designID, key, provider, d.GenerationAttempts, now, correlationID, d.SourceAssetID, d.TemplateVersion, textsDigest, ink)
	sourceDeleteAfter := now.Add(domain.SourceAttachedRetention)
	if err := s.Jobs.BeginGenerating(ctx, job, d, sourceDeleteAfter, expectedAttempts, expectedLatestJobID); err != nil {
		if errors.Is(err, ports.ErrGenerationJobConflict) {
			if existing, found, lookupErr := s.Jobs.GetByIdempotency(ctx, designID, key); lookupErr != nil {
				return JobView{}, fmt.Errorf("generate: conflict idempotency: %w", lookupErr)
			} else if found {
				if !existing.InputMatches(d.SourceAssetID, d.TemplateVersion, textsDigest, ink) {
					return JobView{}, &GenerateError{
						Code: GenerateErrConflict, Message: "idempotency key reused with different inputs",
						JobID: existing.ID, DesignID: designID,
					}
				}
				if err := s.ensureEnqueued(ctx, existing); err != nil {
					return JobView{}, &GenerateError{Code: GenerateErrUnavailable, Message: "enqueue failed", JobID: existing.ID, DesignID: designID}
				}
				return toJobView(existing), nil
			}
			if active, found, lookupErr := s.Jobs.GetActiveByDesign(ctx, designID); lookupErr != nil {
				return JobView{}, fmt.Errorf("generate: conflict active: %w", lookupErr)
			} else if found {
				return JobView{}, &GenerateError{
					Code: GenerateErrConflict, Message: "active generation job exists",
					JobID: active.ID, DesignID: designID,
				}
			}
			return JobView{}, &GenerateError{Code: GenerateErrConflict, Message: "generation job conflict", DesignID: designID}
		}
		if errors.Is(err, ports.ErrDesignConflict) {
			if active, found, lookupErr := s.Jobs.GetActiveByDesign(ctx, designID); lookupErr == nil && found {
				return JobView{}, &GenerateError{Code: GenerateErrConflict, Message: "design conflict", JobID: active.ID, DesignID: designID}
			}
			return JobView{}, &GenerateError{Code: GenerateErrConflict, Message: "design conflict", DesignID: designID}
		}
		return JobView{}, fmt.Errorf("generate: begin: %w", err)
	}

	if err := s.ensureEnqueued(ctx, job); err != nil {
		// Row is queued — client must retry same Idempotency-Key (ensureEnqueued on replay).
		return JobView{}, &GenerateError{Code: GenerateErrUnavailable, Message: "enqueue failed", JobID: job.ID, DesignID: designID}
	}
	return toJobView(job), nil
}

// GetJob returns a job when the caller owns the parent design.
func (s *GenerateService) GetJob(ctx context.Context, jobID, bearerToken string) (JobView, error) {
	if !s.depsReady() {
		return JobView{}, &GenerateError{Code: GenerateErrUnavailable, Message: "generate deps missing"}
	}
	jobID = strings.TrimSpace(jobID)
	bearerToken = strings.TrimSpace(bearerToken)
	now := s.Clock.Now().UTC()
	if jobID == "" || bearerToken == "" {
		return JobView{}, &GenerateError{Code: GenerateErrNotFound, Message: "not found"}
	}
	job, ok, err := s.Jobs.GetByID(ctx, jobID)
	if err != nil {
		return JobView{}, fmt.Errorf("generate: get job: %w", err)
	}
	if !ok {
		return JobView{}, &GenerateError{Code: GenerateErrNotFound, Message: "not found"}
	}
	d, ok, err := s.Designs.GetByID(ctx, job.DesignID)
	if err != nil {
		return JobView{}, fmt.Errorf("generate: get design: %w", err)
	}
	if !ok || !OwnerTokenMatches(bearerToken, d.OwnerTokenHash) {
		return JobView{}, &GenerateError{Code: GenerateErrNotFound, Message: "not found"}
	}
	if !d.ExpiresAt.After(now) || d.Status == domain.DesignExpired {
		return JobView{}, &GenerateError{Code: GenerateErrNotFound, Message: "not found"}
	}
	return toJobView(job), nil
}

func (s *GenerateService) checkCooldown(ctx context.Context, d domain.Design, now time.Time) error {
	if d.GenerationAttempts == 0 {
		return nil
	}
	cooldown := s.Cooldown // 0 disables; defaults applied at plugin Init when config omits the key
	if cooldown <= 0 {
		return nil
	}
	latestID := strings.TrimSpace(d.LatestJobID)
	if latestID == "" {
		// attempts > 0 without a latest job is inconsistent — fail closed.
		return &GenerateError{Code: GenerateErrUnavailable, Message: "latest generation job missing", DesignID: d.ID}
	}
	job, ok, err := s.Jobs.GetByID(ctx, latestID)
	if err != nil {
		return &GenerateError{
			Code: GenerateErrUnavailable, Message: "latest generation job unreadable",
			DesignID: d.ID, JobID: latestID,
			Cause: fmt.Errorf("generate: cooldown job: %w", err),
		}
	}
	if !ok || job.DesignID != d.ID {
		return &GenerateError{
			Code: GenerateErrUnavailable, Message: "latest generation job missing",
			DesignID: d.ID, JobID: latestID,
		}
	}
	if job.IsActive() {
		return &GenerateError{
			Code: GenerateErrCooldown, Message: "cooldown: prior attempt still in flight",
			DesignID: d.ID, JobID: job.ID, RetryAfter: domain.CooldownRetryAfterSeconds(cooldown, cooldown),
		}
	}
	anchor, ok := domain.GenerationJobCooldownAnchor(job)
	if !ok {
		// Terminal without finished_at never clears — fail closed, do not 429 forever.
		return &GenerateError{Code: GenerateErrUnavailable, Message: "latest generation job missing finished_at", DesignID: d.ID, JobID: job.ID}
	}
	if err := domain.CheckGenerationCooldown(anchor, cooldown, now); err != nil {
		var cd *domain.ErrCooldown
		if errors.As(err, &cd) {
			return &GenerateError{
				Code: GenerateErrCooldown, Message: cd.Error(),
				DesignID: d.ID, JobID: job.ID, RetryAfter: domain.CooldownRetryAfterSeconds(cd.RetryAfter, cooldown),
			}
		}
		return err
	}
	return nil
}

func toJobView(j domain.GenerationJob) JobView {
	return JobView{
		ID:             j.ID,
		DesignID:       j.DesignID,
		Status:         j.Status,
		Attempt:        j.Attempt,
		ErrorCode:      j.ErrorCode,
		TerminalReason: j.TerminalReason,
		RetryAfter:     ports.RetryAfterForStatus(j.Status),
	}
}

// checkStoredInputs re-checks a design against its pinned template before a new job: the
// tee colour is set and offered, then the texts pass the create/patch rules again, so
// designs from before a rule change (C8 bottom title, new blocked words) cannot generate.
func (s *GenerateService) checkStoredInputs(ctx context.Context, d domain.Design) error {
	tpl, ok, err := s.Templates.GetPinnedByID(ctx, d.TemplateID)
	if err != nil {
		return fmt.Errorf("generate: template: %w", err)
	}
	if !ok {
		return &GenerateError{Code: GenerateErrTemplateUnavailable, Message: "pinned template missing", DesignID: d.ID}
	}
	if err := checkTeeColour(tpl, d.TeeColour); err != nil {
		var de *DesignError
		if errors.As(err, &de) && de.Code == DesignErrInvalidTeeColour {
			return &GenerateError{Code: GenerateErrInvalidTeeColour, Message: de.Message, Reason: de.Reason, DesignID: d.ID}
		}
		return fmt.Errorf("generate: tee colour: %w", err)
	}
	if err := validateStoredTexts(tpl, d.Texts, s.TextPolicy); err != nil {
		var de *DesignError
		if errors.As(err, &de) && de.Code == DesignErrInvalidTexts {
			return &GenerateError{Code: GenerateErrInvalidTexts, Message: de.Message, Field: de.Field, Reason: de.Reason, DesignID: d.ID}
		}
		return err
	}
	return nil
}

// validateStoredTexts validates stored design texts: the template's fixed keys were merged in
// at create, so they are dropped before the customer-input rules run.
func validateStoredTexts(tpl ports.PublishedTemplate, texts map[string]string, policy domain.TextPolicy) error {
	fixed := make(map[string]struct{}, len(tpl.TextFields.Fixed))
	for _, f := range tpl.TextFields.Fixed {
		fixed[f.Key] = struct{}{}
	}
	input := make(map[string]string, len(texts))
	for k, v := range texts {
		if _, isFixed := fixed[k]; !isFixed {
			input[k] = v
		}
	}
	_, err := validateTextsFromPublished(tpl, input, policy)
	return err
}
