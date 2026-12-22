package postgres

import (
	"reflect"
	"strconv"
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
// The list is a U& escape literal, so the query text stays printable ASCII (logs,
// pg_stat_statements).
func TestBlackPromptSpaceSQL_MatchUnicodeIsSpace(t *testing.T) {
	t.Parallel()
	lit := blackPromptSpaceSQL
	for _, r := range lit {
		if r < 0x20 || r > 0x7e {
			t.Fatalf("query text must be printable ASCII, has %U", r)
		}
	}
	if !strings.HasPrefix(lit, `U&'`) || !strings.HasSuffix(lit, `'`) {
		t.Fatalf("not a U& literal: %s", lit)
	}
	var got []rune
	for _, part := range strings.Split(lit[len(`U&'`):len(lit)-1], `\`)[1:] {
		n, err := strconv.ParseUint(part, 16, 32)
		if len(part) != 4 || err != nil {
			t.Fatalf("escape %q", part)
		}
		got = append(got, rune(n))
	}
	var want []rune
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if unicode.IsSpace(r) {
			want = append(want, r)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("space chars %U, want %U", got, want)
	}
	if !strings.Contains(hasBlackPromptColumn, lit) {
		t.Fatal("hasBlackPromptColumn must trim with this list")
	}
}
