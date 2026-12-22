package postgres

import (
	"reflect"
	"strings"
	"testing"
	"unicode"
)

func TestPublicTemplateColumns_OmitSecrets(t *testing.T) {
	t.Parallel()
	for _, leak := range []string{
		"prompt", "model_parameters", "content_hash",
		"reference_asset", "reference_pattern", "thumbnail_asset", "thumbnail_path",
		"status", "created_at",
	} {
		if strings.Contains(publicTemplateColumns, leak) {
			t.Fatalf("publicTemplateColumns must not include %q:\n%s", leak, publicTemplateColumns)
		}
	}
	for _, need := range []string{
		"id", "slug", "genre", "style_category", "version",
		"photo_requirements", "text_fields", "output_config", "published_at",
	} {
		if !strings.Contains(publicTemplateColumns, need) {
			t.Fatalf("publicTemplateColumns missing %q:\n%s", need, publicTemplateColumns)
		}
	}
}

// The tee-colour column is a yes/no computed in SQL: prompt text never reaches the guest path.
func TestHasBlackPromptColumn_IsBooleanOnly(t *testing.T) {
	t.Parallel()
	if !strings.HasSuffix(strings.TrimSpace(hasBlackPromptColumn), "<> '') AS has_black_prompt") {
		t.Fatalf("hasBlackPromptColumn must be a boolean expression:\n%s", hasBlackPromptColumn)
	}
}

// The SQL "is the black prompt blank" test trims exactly what strings.TrimSpace
// trims in the worker, or a prompt the worker refuses would offer a white tee.
func TestBlackPromptSpaceChars_MatchUnicodeIsSpace(t *testing.T) {
	t.Parallel()
	var want []rune
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if unicode.IsSpace(r) {
			want = append(want, r)
		}
	}
	got := []rune(blackPromptSpaceChars)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("space chars %U, want %U", got, want)
	}
}
