package eval

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/akarso/shopanda/plugins/metaldogs/domain"
	"github.com/akarso/shopanda/plugins/metaldogs/generation"
	"github.com/akarso/shopanda/plugins/metaldogs/generation/ocr"
	"github.com/akarso/shopanda/plugins/metaldogs/generation/openai"
	"github.com/akarso/shopanda/plugins/metaldogs/generation/validate"
)

// Options configures an offline evaluation run.
type Options struct {
	TemplatePath string
	PhotosDir    string
	OutDir       string
	ProviderName string
	OpenAIAPIKey string
	OpenAIModel  string
	OpenAIBase   string
	DogName      string           // sample name for GenerationRequest; default Burek via ParseArgs
	Ink          string           // white (default) or black: which of the template's prompts to use
	Now          func() time.Time // optional; defaults to time.Now.UTC
}

// Run loads the template, generates one output per photo, and writes a report.
func Run(ctx context.Context, opts Options) (Report, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if opts.TemplatePath == "" {
		return Report{}, fmt.Errorf("eval: --template is required")
	}
	if opts.PhotosDir == "" {
		return Report{}, fmt.Errorf("eval: --photos is required")
	}
	if opts.OutDir == "" {
		return Report{}, fmt.Errorf("eval: --out is required")
	}
	now := opts.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}

	def, err := LoadTemplate(opts.TemplatePath)
	if err != nil {
		return Report{}, err
	}
	ink := opts.Ink
	if ink == "" {
		ink = domain.InkWhite
	}
	if def.Prompt, err = def.PromptForInk(ink); err != nil {
		return Report{}, err
	}
	if opts.DogName != "" {
		def.DogName = opts.DogName
	} else if def.DogName == "" {
		def.DogName = "Burek"
	}
	provider, err := resolveProvider(opts)
	if err != nil {
		return Report{}, err
	}
	photos, err := listPhotos(opts.PhotosDir)
	if err != nil {
		return Report{}, err
	}
	if len(photos) == 0 {
		return Report{}, fmt.Errorf("eval: no photos in %s (want .jpg/.jpeg/.png)", opts.PhotosDir)
	}
	if err := ensureEmptyOutDir(opts.OutDir); err != nil {
		return Report{}, err
	}

	report := Report{
		GeneratedAt:   now(),
		TemplateID:    def.ID,
		PromptVersion: def.PromptVersion,
		Ink:           ink,
		Provider:      provider.Name(),
		TemplateModel: def.Model,
		DogName:       def.DogName,
		Parameters:    def.Parameters,
		OutDir:        opts.OutDir,
		Samples:       make([]SampleResult, 0, len(photos)),
	}

	written := map[string]string{} // outName → photo that claimed it
	for _, photoPath := range photos {
		sample := runOne(ctx, provider, def, ink, photoPath, opts.OutDir, written)
		report.Samples = append(report.Samples, sample)
	}

	if _, err := WriteReport(opts.OutDir, report); err != nil {
		return Report{}, err
	}
	return report, nil
}

func resolveProvider(opts Options) (generation.ImageProvider, error) {
	switch opts.ProviderName {
	case "", "fake":
		return generation.Fake(), nil
	case openai.Name:
		return openai.New(openai.Config{
			APIKey:  opts.OpenAIAPIKey,
			BaseURL: opts.OpenAIBase,
			Model:   opts.OpenAIModel,
		})
	default:
		return nil, fmt.Errorf("eval: unknown provider %q (want fake|openai)", opts.ProviderName)
	}
}

func ensureEmptyOutDir(outDir string) error {
	if err := os.MkdirAll(outDir, 0o750); err != nil {
		return fmt.Errorf("eval: mkdir out: %w", err)
	}
	entries, err := os.ReadDir(outDir)
	if err != nil {
		return fmt.Errorf("eval: read out: %w", err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue // allow .gitkeep / editor crumbs
		}
		return fmt.Errorf("eval: --out %s is not empty (%s); use a fresh empty directory", outDir, e.Name())
	}
	return nil
}

func skippedValidation(msg string) ValidationResult {
	return ValidationResult{
		Status:  "skipped",
		Message: msg,
	}
}

func runOne(ctx context.Context, provider generation.ImageProvider, def TemplateDef, ink, photoPath, outDir string, written map[string]string) SampleResult {
	base := filepath.Base(photoPath)
	sample := SampleResult{
		PhotoName:  base,
		NameCheck:  ocr.NameHeuristic(def.DogName),
		Validation: skippedValidation(validationSkippedNoGenerate),
	}
	raw, err := os.ReadFile(photoPath)
	if err != nil {
		sample.Error = err.Error()
		sample.ErrorClass = string(generation.ErrorPermanent)
		return sample
	}
	if len(raw) > generation.MaxPhotoBytes {
		sample.Error = fmt.Sprintf("photo exceeds %d bytes", generation.MaxPhotoBytes)
		sample.ErrorClass = string(generation.ErrorRejectedInput)
		return sample
	}

	req := generation.GenerationRequest{
		PhotoBytes:    raw,
		PhotoName:     base,
		Prompt:        def.Prompt,
		PromptVersion: def.PromptVersion,
		DogName:       def.DogName,
		Ink:           ink,
		Provider:      provider.Name(),
		Model:         def.Model,
		Parameters:    def.Parameters,
	}
	res, err := provider.Generate(ctx, req)
	if err != nil {
		sample.Error = err.Error()
		sample.ErrorClass = string(generation.ClassifyError(err))
		return sample
	}

	// Provider returned bytes; any persist failure below is not a generate miss.
	sample.Validation = skippedValidation(validationSkippedNoPersist)

	outName := outputPNGName(base)
	if prev, ok := written[outName]; ok {
		sample.Error = fmt.Sprintf("output name collision: %q already written for %q", outName, prev)
		sample.ErrorClass = string(generation.ErrorPermanent)
		return sample
	}
	outPath := filepath.Join(outDir, outName)
	if _, err := os.Stat(outPath); err == nil {
		sample.Error = fmt.Sprintf("output path already exists: %s", outName)
		sample.ErrorClass = string(generation.ErrorPermanent)
		return sample
	} else if !os.IsNotExist(err) {
		sample.Error = err.Error()
		sample.ErrorClass = string(generation.ErrorPermanent)
		return sample
	}
	if err := os.WriteFile(outPath, res.ImagePNG, 0o640); err != nil {
		sample.Error = err.Error()
		sample.ErrorClass = string(generation.ErrorPermanent)
		return sample
	}
	written[outName] = base
	sample.OutputFile = outName
	sample.ProviderReqID = res.ProviderReqID
	sample.ProviderModel = res.Model
	sample.LatencyMS = res.Latency.Milliseconds()
	sample.CostMinorUnits = res.CostMinorUnits
	sample.UsageInputTokens = res.UsageInputTokens
	sample.UsageOutputTokens = res.UsageOutputTokens
	sample.UsageTotalTokens = res.UsageTotalTokens
	sample.HasAlpha = res.HasAlpha

	vr := validate.Validate(res.ImagePNG, def.OutputConfig, ink)
	sample.Validation = ValidationResult{
		Status:   vr.Status,
		Codes:    vr.Codes,
		Warnings: vr.Warnings,
		Message:  vr.Message,
	}
	if vr.Failed() {
		sample.Error = vr.Message
		sample.ErrorClass = string(generation.ErrorValidationFailed)
	}
	return sample
}

// outputPNGName keeps the original basename (including extension) so dog.jpg and
// dog.jpeg cannot overwrite each other.
func outputPNGName(photoBase string) string {
	return photoBase + ".png"
}

func listPhotos(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("eval: read photos dir: %w", err)
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		switch strings.ToLower(filepath.Ext(name)) {
		case ".jpg", ".jpeg", ".png":
			out = append(out, filepath.Join(dir, name))
		}
	}
	sort.Strings(out)
	return out, nil
}
