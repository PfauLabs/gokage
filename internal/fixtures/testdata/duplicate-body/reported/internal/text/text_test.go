package text

import (
	"strings"
	"testing"
)

// slow repeats Slug on purpose. Tests may have copies of what they check.
func slow(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	return strings.ReplaceAll(s, " ", "-")
}

func TestSlug(t *testing.T) {
	if Slug(" A b") != slow(" A b") {
		t.Fail()
	}
}
