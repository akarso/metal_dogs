package eval

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/akarso/shopanda/plugins/metaldogs/generation"
	"github.com/akarso/shopanda/plugins/metaldogs/generation/ocr"
)

// ValidationResult records the G3/G6 output checks for one sample.
// Status is pass|fail after bytes are validated, or skipped when validation never ran
// (pre-generate failure, or post-generate persist/collision failure).
// Codes are hard failures; Warnings is always empty since G6 (kept for old reports).
type ValidationResult struct {
	Status   string   `json:"status"` // pass | fail | skipped
	Codes    []string `json:"codes,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
	Message  string   `json:"message,omitempty"`
}

const (
	validationSkippedNoGenerate = "validation skipped: generate did not run"
	validationSkippedNoPersist  = "validation skipped: output was not persisted"
)

// SampleResult is one photo's generation outcome in the report.
type SampleResult struct {
	PhotoName         string           `json:"photo_name"`
	OutputFile        string           `json:"output_file,omitempty"`
	ProviderReqID     string           `json:"provider_request_id,omitempty"`
	ProviderModel     string           `json:"provider_model,omitempty"`
	LatencyMS         int64            `json:"latency_ms"`
	CostMinorUnits    int64            `json:"cost_minor_units"`
	UsageInputTokens  int              `json:"usage_input_tokens,omitempty"`
	UsageOutputTokens int              `json:"usage_output_tokens,omitempty"`
	UsageTotalTokens  int              `json:"usage_total_tokens,omitempty"`
	HasAlpha          bool             `json:"has_alpha"`
	Error             string           `json:"error,omitempty"`
	ErrorClass        string           `json:"error_class,omitempty"`
	NameCheck         ocr.Result       `json:"name_check"`
	Validation        ValidationResult `json:"validation"`
}

// Report is the JSON summary written next to output images.
type Report struct {
	GeneratedAt   time.Time             `json:"generated_at"`
	TemplateID    string                `json:"template_id"`
	PromptVersion string                `json:"prompt_version"`
	Ink           string                `json:"ink"`
	Provider      string                `json:"provider"`
	TemplateModel string                `json:"template_model,omitempty"`
	DogName       string                `json:"dog_name,omitempty"`
	Parameters    generation.Parameters `json:"parameters"`
	OutDir        string                `json:"out_dir"`
	Samples       []SampleResult        `json:"samples"`
}

// WriteReport encodes report as indented JSON at outDir/report.json.
func WriteReport(outDir string, report Report) (string, error) {
	if err := os.MkdirAll(outDir, 0o750); err != nil {
		return "", fmt.Errorf("eval: mkdir out: %w", err)
	}
	path := filepath.Join(outDir, "report.json")
	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return "", fmt.Errorf("eval: marshal report: %w", err)
	}
	raw = append(raw, '\n')
	if err := os.WriteFile(path, raw, 0o640); err != nil {
		return "", fmt.Errorf("eval: write report: %w", err)
	}
	return path, nil
}
