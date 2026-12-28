package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/PfauLabs/gokage/internal/config"
	"github.com/PfauLabs/gokage/internal/rule"
)

func TestParse(t *testing.T) {
	tests := []struct {
		args string
		want Options
	}{
		{"", Options{}},
		{"check", Options{}},
		{"check ..", Options{Dir: ".."}},
		{".. --json", Options{Dir: "..", Format: JSON}},
		{"-- ..", Options{Dir: ".."}},
		{"fix .. --dry-run --allow-dirty", Options{Command: Fix, Dir: "..", DryRun: true, AllowDirty: true}},
		{"--json fix --dry-run", Options{Command: Fix, Format: JSON, DryRun: true}},
		{"--format sarif --color=always", Options{Format: SARIF, Color: Always}},
		{"--profile slop,architecture --profile=experimental",
			Options{Rules: config.Selection{Profiles: []rule.Profile{rule.Slop, rule.Architecture, rule.Experimental}}}},
		{"--profile all", Options{Rules: config.Selection{Profiles: rule.Profiles}}},
		{"--only silent-error,,unwired-code --only duplicate-body --ignore=unwired-code", Options{Rules: config.Selection{
			Only:   []*rule.Rule{rule.SilentError, rule.UnwiredCode, rule.DuplicateBody},
			Ignore: []*rule.Rule{rule.UnwiredCode},
		}}},
		{"--only=", Options{}},
		{"--baseline a=b.json --write-baseline=c.json", Options{Baseline: "a=b.json", WriteBaseline: "c.json"}},
		{"--since origin/main", Options{Since: "origin/main"}},
		{"--tags a,b --tags=c", Options{Tags: []string{"a", "b", "c"}}},
		{"-h --nonsense", Options{Command: Help}},
		{"--help", Options{Command: Help}},
		{"-V", Options{Command: Version}},
		{"fix --version", Options{Command: Version}},
	}
	for _, tt := range tests {
		t.Run(tt.args, func(t *testing.T) {
			got, err := Parse(strings.Fields(tt.args))
			if err != nil {
				t.Fatal(err)
			}
			want := tt.want
			if want.Dir == "" && want.Command != Help && want.Command != Version {
				want.Dir = "."
			}
			if want.Format == "" {
				want.Format = Text
			}
			if want.Color == "" {
				want.Color = Auto
			}
			if !reflect.DeepEqual(*got, want) {
				t.Errorf("got  %+v\nwant %+v", *got, want)
			}
		})
	}
	if o, err := Parse([]string{"--tags", "a b"}); err != nil || len(o.Tags) != 2 {
		t.Errorf("tags with a space: %+v, %v", o, err)
	}
}

func TestMistakes(t *testing.T) {
	file := filepath.Join(t.TempDir(), "a.go")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"chekc"}, "unknown command or path `chekc`"},
		{[]string{"check", "fix"}, "unknown command or path `fix`"},
		{[]string{file}, "`" + file + "` is not a directory"},
		{[]string{"--since="}, "--since needs a value"},
		{[]string{"fix", "--since", "main"}, "--since only works with `gokage check` that reports findings"},
		{[]string{"--since", "main", "--write-baseline", "b.json"}, "--since only works with `gokage check` that reports findings"},
		{[]string{".", ".."}, "unexpected argument `..`"},
		{[]string{".", "check"}, "unexpected argument `check`"},
		{[]string{"--fast"}, "unknown option `--fast`"},
		{[]string{"--fast=1"}, "unknown option `--fast`"},
		{[]string{"-x"}, "unknown option `-x`"},
		{[]string{"--dry-run"}, "unknown option `--dry-run`"},
		{[]string{"check", "--allow-dirty"}, "unknown option `--allow-dirty`"},
		{[]string{"--json=no"}, "`--json` does not take a value"},
		{[]string{"--help=1"}, "`--help` does not take a value"},
		{[]string{"fix", "--allow-dirty="}, "`--allow-dirty` does not take a value"},
		{[]string{"--profile"}, "--profile needs a value"},
		{[]string{"--write-baseline", ""}, "--write-baseline needs a value"},
		{[]string{"--profile", "strict"}, "unknown profile `strict` (known profiles: slop, architecture, experimental, all)"},
		{[]string{"--format", "xml"}, "unknown format `xml` (known formats: text, json, sarif)"},
		{[]string{"--color", "yes"}, "unknown color mode `yes` (known modes: auto, always, never)"},
		{[]string{"fix", "--write-baseline", "b.json"}, "`gokage fix` does not write a baseline"},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			if _, err := Parse(tt.args); err == nil || err.Error() != tt.want {
				t.Errorf("got %v, want %s", err, tt.want)
			}
		})
	}
	if _, err := Parse([]string{"--only", "silent-eror"}); err == nil || !strings.HasPrefix(err.Error(), "unknown rule `silent-eror`") {
		t.Errorf("unknown rule: %v", err)
	}
}

func TestUsage(t *testing.T) {
	usage := Usage()
	for _, r := range rule.All {
		if !strings.Contains(usage, r.Name) {
			t.Errorf("no %s", r.Name)
		}
	}
	for line := range strings.Lines(usage) {
		if len(line) > 81 || strings.Contains(line, "%!") {
			t.Errorf("bad line %q", line)
		}
	}
}

func TestColor(t *testing.T) {
	if !Always.Enabled() || Never.Enabled() {
		t.Error("always or never is not taken at its word")
	}
	t.Setenv("NO_COLOR", "1")
	if Auto.Enabled() {
		t.Error("colors in spite of NO_COLOR")
	}
}
