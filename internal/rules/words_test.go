package rules

import (
	"slices"
	"testing"
)

func TestWords(t *testing.T) {
	for name, want := range map[string][]string{
		"latestVersion":    {"latest", "version"},
		"newHTTPTest_util": {"new", "http", "test", "util"},
		"DNS2Name":         {"dns", "name"},
		"_":                nil,
	} {
		if got := words(name); !slices.Equal(got, want) {
			t.Errorf("words(%q) = %q, want %q", name, got, want)
		}
	}
	for name, want := range map[string]bool{"Close": true, "closeAll": true, "ShutDown": true, "Cancel": true, "releaseLock": true,
		"closestMirror": false, "CancelOrder": false, "ReleaseNotes": false, "latestRelease": false, "nonstop": false} {
		if endsSomething(name) != want {
			t.Errorf("endsSomething(%q) = %v", name, !want)
		}
	}
	for name, want := range map[string]bool{"fakeClock": true, "MockStore": true, "NoOpLogger": true, "stubborn": false, "Spyglass": false} {
		if isMock(name) != want {
			t.Errorf("isMock(%q) = %v", name, !want)
		}
	}
}
