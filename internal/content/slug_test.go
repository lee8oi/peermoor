package content

import (
	"strings"
	"testing"
)

func TestValidSlug(t *testing.T) {
	valid := []struct {
		name string
		slug string
	}{
		{"single letter", "a"},
		{"word", "exchange"},
		{"hyphenated", "brass-token"},
		{"leading digit after first char", "a0"},
		{"trailing hyphen", "a-"},
		{"digits inside", "room-2b"},
		{"max length 32", "a" + strings.Repeat("b", 31)},
	}
	for _, tc := range valid {
		t.Run("valid/"+tc.name, func(t *testing.T) {
			if !ValidSlug(tc.slug) {
				t.Errorf("ValidSlug(%q) = false, want true", tc.slug)
			}
		})
	}

	invalid := []struct {
		name string
		slug string
	}{
		{"empty", ""},
		{"hyphen first", "-a"},
		{"digit first", "1a"},
		{"uppercase first", "A"},
		{"uppercase inside", "aB"},
		{"underscore", "a_b"},
		{"space", "a b"},
		{"dot", "a.b"},
		{"length 33", "a" + strings.Repeat("b", 32)},
		{"too long word", strings.Repeat("a", 33)},
		{"non-ascii first", "é"},
		{"non-ascii inside", "aé"},
	}
	for _, tc := range invalid {
		t.Run("invalid/"+tc.name, func(t *testing.T) {
			if ValidSlug(tc.slug) {
				t.Errorf("ValidSlug(%q) = true, want false", tc.slug)
			}
		})
	}
}
