package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/PfauLabs/gokage/internal/rule"
)

func load(t *testing.T, text string) (*Config, error) {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, FileName), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return Load(root)
}

func TestLoad(t *testing.T) {
	c, err := load(t, strings.ReplaceAll(`# settings
profile = ["slop", "experimental"]
ignore = ["duplicate-body"]
exclude_paths = ["third/**"]
generated = ["**/*.pb.go"]
tags = ["foo", "bar"]

[api]
public = ["pkg/**"]

[rules.silent-error]
exclude_paths = ["cmd"]

[models.errors]
harmless = ["example.com/m.Close"]
`, "\n", "\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(c.Profiles, []rule.Profile{rule.Slop, rule.Experimental}) || c.Only != nil ||
		!slices.Equal(c.Ignore, []*rule.Rule{rule.DuplicateBody}) || !slices.Equal(c.Tags, []string{"foo", "bar"}) {
		t.Errorf("got %+v", c)
	}
	if c.Public.Mode != "" || !c.Public.Patterns.Match("pkg/api") || c.Public.Patterns.Match("internal") {
		t.Errorf("public %+v", c.Public)
	}
	if got := c.Models.Errors.Harmless; !slices.Equal(got, []string{"example.com/m.Close"}) {
		t.Errorf("harmless %q", got)
	}
	for _, tt := range []struct {
		r    *rule.Rule
		file string
		want bool
	}{
		{rule.SilentError, "a.go", false},
		{rule.SilentError, "cmd/a.go", true},
		{rule.UnwiredCode, "cmd/a.go", false},
		{rule.UnwiredCode, "third/x/a.go", true},
		{rule.UnwiredCode, "api/a.pb.go", true},
	} {
		if got := c.Excluded(tt.r, tt.file); got != tt.want {
			t.Errorf("Excluded(%s, %s) = %v", tt.r.Name, tt.file, got)
		}
	}
}

func TestLoadWithoutFile(t *testing.T) {
	c, err := Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if c.Public.Mode != "auto" || c.Profiles != nil || c.Excluded(rule.SilentError, "a.go") {
		t.Errorf("got %+v", c)
	}
}

func TestMistakes(t *testing.T) {
	tests := []struct {
		text string
		want []string
	}{
		{"\nprofiles = \"slop\"\n", []string{"line 2", "profiles", "unknown key"}},
		{"[rules.tangel]\nenabled = false\n", []string{"line 1", "unknown rule `tangel`", "silent-error"}},
		{"[rules.silent-error]\n\nenable = false\n", []string{"line 3", "rules.silent-error.enable", "unknown key"}},
		{"[rules.silent-error.more]\nx = 1\n", []string{"line 1", "unknown key"}},
		{"rules.silent-error.enabled = 1\n", []string{"line 1", "expected true or false"}},
		{"rules = 1\n", []string{"line 1", "expected a table"}},
		{"[api]\npublik = \"all\"\n", []string{"line 2", "api.publik", "unknown key"}},
		{"[api]\npublic = \"some\"\n", []string{"line 2", "unknown value `some`", "auto, none, all"}},
		{"[surprise]\nx = 1\n", []string{"line 1", "surprise", "unknown key"}},
		{"profile = \"strict\"\n", []string{"line 1", "unknown profile `strict`", "slop, architecture, experimental, all"}},
		{"only = [\"silent-eror\"]\n", []string{"line 1", "unknown rule `silent-eror`"}},
		{"only = \"silent-error\"\n", []string{"line 1", "expected a list of strings"}},
		{"tags = [\"a\", 1]\n", []string{"line 1", "expected a list of strings"}},
		{"exclude_paths = ['a\\b']\n", []string{"line 1", "separate directories with `/`"}},
		{"models = 1\n", []string{"models"}},
		{"\n[models.errors]\nharmless = 1\n", []string{"line 3", "models.errors.harmless"}},
		{"[[models.blocking]]\nname = \"x\"\n", []string{"unknown key `models.blocking`"}},
		{"profile = \"slop\"\nonly = [\"silent-error\"]\n", []string{"not both"}},
		{"profile = \n", []string{"line 1"}},
		// The first of two mistakes, on every run.
		{"b = 1\na = 1\nc = 1\nd = 1\n", []string{"line 1"}},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			_, err := load(t, tt.text)
			if err == nil {
				t.Fatal("no error")
			}
			for _, want := range append(tt.want, FileName) {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("%q does not contain %q", err, want)
				}
			}
		})
	}
}

func TestSelected(t *testing.T) {
	// The real table changes with every promoted rule.
	s := &rule.Rule{Name: "s", Profile: rule.Slop}
	a := &rule.Rule{Name: "a", Profile: rule.Architecture}
	e := &rule.Rule{Name: "e", Profile: rule.Experimental}
	saved := rule.All
	rule.All = []*rule.Rule{s, a, e}
	defer func() { rule.All = saved }()

	tests := []struct {
		name string
		cli  Selection
		file string
		want string
	}{
		{"default", Selection{}, "", "s a"},
		{"profile", Selection{Profiles: []rule.Profile{rule.Experimental}}, "", "e"},
		{"all", Selection{Profiles: rule.Profiles}, "", "s a e"},
		{"only", Selection{Only: []*rule.Rule{e, s}}, "", "s e"},
		{"ignore", Selection{Ignore: []*rule.Rule{s}}, "", "a"},
		{"only and ignore", Selection{Only: []*rule.Rule{e, s}, Ignore: []*rule.Rule{e}}, "", "s"},
		{"file profile", Selection{}, `profile = "architecture"`, "a"},
		{"file profiles", Selection{}, `profile = ["slop", "all"]`, "s a e"},
		{"file only", Selection{}, `only = ["a", "e"]`, "a e"},
		{"file only and ignore", Selection{}, "only = [\"a\", \"e\"]\nignore = [\"a\"]", "e"},
		{"profile beats file only", Selection{Profiles: []rule.Profile{rule.Slop}}, `only = ["a"]`, "s"},
		{"file adds and removes", Selection{}, "[rules.e]\nenabled = true\n[rules.s]\nenabled = false", "a e"},
		{"file changes a profile", Selection{Profiles: []rule.Profile{rule.Slop}}, "[rules.e]\nenabled = true", "s e"},
		{"ignore beats enabled", Selection{Ignore: []*rule.Rule{e}}, "[rules.e]\nenabled = true", "s a"},
		{"only beats the file", Selection{Only: []*rule.Rule{s}}, "ignore = [\"s\"]\n[rules.e]\nenabled = true\n[rules.s]\nenabled = false", "s"},
		{"nothing left", Selection{Only: []*rule.Rule{s}, Ignore: []*rule.Rule{s}}, "", "error"},
		{"empty only", Selection{}, `only = []`, "error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := load(t, tt.file)
			if err != nil {
				t.Fatal(err)
			}
			rules, err := Selected(tt.cli, c)
			var names []string
			for _, r := range rules {
				names = append(names, r.Name)
			}
			got := strings.Join(names, " ")
			if err != nil {
				got = "error"
			}
			if got != tt.want {
				t.Errorf("got %q (%v), want %q", got, err, tt.want)
			}
		})
	}
}
