package config

import (
	"strings"
	"testing"
)

func TestGlobs(t *testing.T) {
	tests := []struct {
		pattern, path string
		want          bool
	}{
		{"internal/gen", "internal/gen/a.go", true},
		{"./internal/gen/", "internal/gen/a.go", true},
		{"internal/gen/**", "internal/gen/deep/a.go", true},
		{"**/gen.go", "a/b/gen.go", true},
		{"**/gen.go", "gen.go", true},
		{"**", "a/b.go", true},
		{"a/**/b/*.go", "a/b/c.go", true},
		{"**/a/**/b/*.go", "x/a/y/z/b/c.go", true},
		{"services/*/legacy", "services/app/legacy/old.go", true},
		{"internal/*.go", "internal/a.go", true},
		{"internal/l?b.go", "internal/lib.go", true},
		{"internal/l?b.go", "internal/lжb.go", true},
		{"internal/[a-c].go", "internal/b.go", true},
		{"*_gen.go", "a_gen.go", true},
		{"internal/*.go", "internal/net/a.go", false},
		{"internal/gen", "internal/generated/a.go", false},
		{"*.go", "internal/a.go", false},
		{"internal/?.go", "internal/жж.go", false},
		{"a/**/b", "a/c", false},
		{"a/b/c", "a/b", false},
		{"internal/[a-c].go", "internal/d.go", false},
		// Takes for ever if every wildcard tries everything.
		{strings.Repeat("**/a/", 12) + "b.go", strings.Repeat("a/", 25) + "c.go", false},
		{strings.Repeat("*a", 20) + "b", strings.Repeat("a", 40), false},
	}
	for _, tt := range tests {
		globs, err := parseGlobs([]string{"never/this", tt.pattern})
		if err != nil {
			t.Fatal(err)
		}
		if got := globs.Match(tt.path); got != tt.want {
			t.Errorf("%s on %s: got %v", tt.pattern, tt.path, got)
		}
	}
	for _, bad := range []string{`internal\gen`, "a/[b"} {
		if _, err := parseGlobs([]string{bad}); err == nil {
			t.Errorf("%s is no error", bad)
		}
	}
}
