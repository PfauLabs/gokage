package rules

import (
	"slices"
	"testing"
)

func TestFixedParts(t *testing.T) {
	for format, want := range map[string][]string{
		"no verb":                 {"no verb"},
		"%s: not found":           {"", ": not found"},
		"disk %d is 100%% busy":   {"disk ", " is 100% busy"},
		"%[1]q and %-5.2f, %%%v%": {"", " and ", ", %", "%"},
	} {
		if got := fixedParts(format); !slices.Equal(got, want) {
			t.Errorf("fixedParts(%q) = %q, want %q", format, got, want)
		}
	}
}
