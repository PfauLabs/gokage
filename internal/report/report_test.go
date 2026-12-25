package report

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/rule"
)

func finding(r *rule.Rule, at diag.Location) *diag.Finding {
	return &diag.Finding{
		Rule: r, Key: "m.f", Message: "`f` is <bad> & old", At: at,
		Evidence: []string{"no caller"}, Fix: "delete `f`", LegitIf: "the API is frozen",
	}
}

func render(t *testing.T, r *diag.Report, color bool) string {
	t.Helper()
	var out strings.Builder
	if err := Text(&out, r, color); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func write(t *testing.T, root, name, text string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestText(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a/a.go", "package a\r\n\r\nfunc f() {\r\n\tg(\"é\", x)\r\n}\r\n")
	fixable := finding(rule.UnwiredCode, diag.Location{File: "a/a.go", Line: 3, Column: 6, EndLine: 3, EndColumn: 7})
	fixable.Edits = []diag.Edit{{File: "a/a.go"}}
	r := &diag.Report{
		Root: root,
		Findings: []*diag.Finding{
			finding(rule.SilentError, diag.Location{}),
			finding(rule.SilentError, diag.Location{File: "gone.go", Line: 100, Column: 1, EndLine: 100, EndColumn: 2}),
			finding(rule.SilentError, diag.Location{File: "a/a.go", Line: 4, Column: 9, EndLine: 4, EndColumn: 10}),
			fixable,
		},
		Notes: []diag.Note{
			{Message: "one", At: diag.Location{File: "a/a.go", Line: 1, Column: 2, EndLine: 1, EndColumn: 3}},
			{Message: "two"},
		},
		Suppressed: 1,
		Baselined:  3,
	}
	want := "error[unwired-code]: `f` is <bad> & old\n" +
		"  --> a/a.go:3:6\n" +
		"   |\n" +
		" 3 | func f() {\n" +
		"   |      ^\n" +
		"   = evidence: no caller\n" +
		"   = fix: delete `f`\n" +
		"   = legit if: the API is frozen; then add `//gokage:ignore unwired-code <reason>`\n" +
		"\n" +
		"warning[silent-error]: `f` is <bad> & old\n" +
		"  --> a/a.go:4:9\n" +
		"   |\n" +
		" 4 |     g(\"é\", x)\n" +
		"   |            ^\n" +
		"   = evidence: no caller\n" +
		"   = fix: delete `f`\n" +
		"   = legit if: the API is frozen; then add `//gokage:ignore silent-error <reason>`\n" +
		"\n" +
		"warning[silent-error]: `f` is <bad> & old\n" +
		"   --> gone.go:100:1\n" +
		"    = evidence: no caller\n" +
		"    = fix: delete `f`\n" +
		"    = legit if: the API is frozen; then add `//gokage:ignore silent-error <reason>`\n" +
		"\n" +
		"warning[silent-error]: `f` is <bad> & old\n" +
		"   = evidence: no caller\n" +
		"   = fix: delete `f`\n" +
		"   = legit if: the API is frozen; then add `//gokage:ignore silent-error <reason>`\n" +
		"\n" +
		"note: one\n" +
		"  --> a/a.go:1:2\n" +
		"note: two\n" +
		"\n" +
		"4 findings in 2 files (1 suppressed, 3 baselined)\n" +
		"gokage: `gokage fix` can fix 1 of them by itself\n"
	if got := render(t, r, false); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if r.Findings[0].At.File != "" {
		t.Error("Text reordered the report")
	}
}

func TestTextColorAndSummary(t *testing.T) {
	slop := &rule.Rule{Name: "slop-rule", Profile: rule.Slop}
	tests := []struct {
		name   string
		report diag.Report
		color  bool
		want   string
	}{
		{"clean", diag.Report{Baselined: 1}, false, "gokage: no findings (1 baselined)\n"},
		{"clean in color", diag.Report{Baselined: 1}, true, "\x1b[1mgokage: no findings (1 baselined)\x1b[0m\n"},
		{
			"finding in color",
			diag.Report{Findings: []*diag.Finding{finding(slop, diag.Location{})}},
			true,
			"\x1b[1;31merror[slop-rule]\x1b[0m\x1b[1m: `f` is <bad> & old\x1b[0m\n" +
				"   \x1b[1;36m= evidence:\x1b[0m no caller\n" +
				"   \x1b[1;36m=\x1b[0m \x1b[1;32mfix:\x1b[0m delete `f`\n" +
				"   \x1b[1;36m=\x1b[0m \x1b[33mlegit if:\x1b[0m the API is frozen; then add `//gokage:ignore slop-rule <reason>`\n" +
				"\n" +
				"\x1b[1;31m1 finding\x1b[0m\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := render(t, &tt.report, tt.color); got != tt.want {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestSnippet(t *testing.T) {
	long := strings.Repeat("a", 80) + "target" + strings.Repeat("b", 120)
	tests := []struct {
		name          string
		line          string
		column, end   int
		moreLines     bool
		text          string
		offset, width int
	}{
		{"tabs before", "\t\tvalue := 42", 3, 8, false, "        value := 42", 8, 5},
		{"tab in the middle", "var\tval = 1", 5, 8, false, "var val = 1", 4, 3},
		{"tab inside", "a\tb", 1, 4, false, "a   b", 0, 5},
		{"one byte is not one character", "жук(x)", 5, 6, false, "жук(x)", 4, 1},
		{"wide characters", `f("日本", x)`, 3, 7, false, `f("日本", x)`, 2, 6},
		{"after wide characters", `f("日本", x)`, 9, 10, false, `f("日本", x)`, 10, 1},
		{"combining mark", "e\u0301 = x", 6, 7, false, "e\u0301 = x", 4, 1},
		{"later lines", "\tgo func() {  ", 2, 3, true, "    go func() {  ", 4, 11},
		{"no width", "x := 1", 1, 1, false, "x := 1", 0, 1},
		{"past the end", "x", 9, 12, false, "x", 1, 1},
		{"empty line", "", 1, 2, false, "", 0, 1},
		{"long, both sides cut", long, 81, 87, false, "…" + long[50:168] + "…", 31, 6},
		{"long, right side cut", long, 1, 201, false, long[:119] + "…", 0, 119},
		{"long, left side cut", long, 200, 201, false, "…" + long[169:], 31, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			at := diag.Location{Line: 1, Column: tt.column, EndLine: 1, EndColumn: tt.end}
			if tt.moreLines {
				at.EndLine = 3
			}
			text, offset, width := snippet(tt.line, at)
			if text != tt.text || offset != tt.offset || width != tt.width {
				t.Errorf("got %q %d %d, want %q %d %d", text, offset, width, tt.text, tt.offset, tt.width)
			}
			if n := len([]rune(text)); n > maxSnippet {
				t.Errorf("%d characters", n)
			}
		})
	}
}

func TestJSON(t *testing.T) {
	r := &diag.Report{
		Findings: []*diag.Finding{
			finding(rule.SilentError, diag.Location{File: "a/a.go", Line: 4, Column: 9, EndLine: 5, EndColumn: 10}),
			{Rule: rule.DuplicateBody, Key: "k"},
		},
		Notes:      []diag.Note{{Message: "one"}},
		Suppressed: 1,
	}
	var out strings.Builder
	if err := JSON(&out, r, "1.2.3"); err != nil {
		t.Fatal(err)
	}
	first := `{
  "schema_version": 2,
  "tool": {
    "name": "gokage",
    "version": "1.2.3"
  },
  "count": 2,
  "suppressed": 1,
  "baselined": 0,
  "findings": [
    {
      "rule": "silent-error",
      "severity": "warning",
      "profile": "experimental",
      "category": "Error discipline",
      "fingerprint": "` + r.Findings[0].Fingerprint() + `",
      "message": "` + "`f` is <bad> & old" + `",
      "location": {
        "file": "a/a.go",
        "line": 4,
        "column": 9,
        "end_line": 5,
        "end_column": 10
      },
      "evidence": [
        "no caller"
      ],
      "fix": "delete ` + "`f`" + `",
      "legit_if": "the API is frozen; then add ` + "`//gokage:ignore silent-error <reason>`" + `",
      "suppress": "//gokage:ignore silent-error <reason>",
      "docs_url": "https://github.com/PfauLabs/gokage/blob/main/docs/rules/silent-error.md"
    },
`
	if !strings.HasPrefix(out.String(), first) {
		t.Errorf("got:\n%s\nwant it to start with:\n%s", out.String(), first)
	}
	last := `      "location": null,
      "evidence": [],
`
	if !strings.Contains(out.String(), last) {
		t.Errorf("got:\n%s\nwant it to contain:\n%s", out.String(), last)
	}

	out.Reset()
	if err := JSON(&out, &diag.Report{}, ""); err != nil {
		t.Fatal(err)
	}
	if want := "  \"findings\": [],\n  \"notes\": []\n}\n"; !strings.HasSuffix(out.String(), want) {
		t.Errorf("got:\n%s\nwant it to end with:\n%s", out.String(), want)
	}
}

func TestSARIF(t *testing.T) {
	root := t.TempDir()
	r := &diag.Report{Root: root, Findings: []*diag.Finding{
		finding(rule.DuplicateBody, diag.Location{File: "a/a.go", Line: 4, Column: 9, EndLine: 5, EndColumn: 10}),
		finding(rule.SilentError, diag.Location{}),
	}}
	type place struct {
		ArtifactLocation struct{ URI, URIBaseID string }
		Region           struct{ StartLine, StartColumn, EndLine, EndColumn int }
	}
	var log struct {
		Schema  string `json:"$schema"`
		Version string
		Runs    []struct {
			ColumnKind string
			Tool       struct {
				Driver struct {
					Name, Version, SemanticVersion string
					Rules                          []struct {
						ID, HelpURI          string
						Help                 struct{ Text string }
						DefaultConfiguration struct{ Level string }
						Properties           struct{ Tags []string }
					}
				}
			}
			Results []struct {
				RuleID, Level       string
				RuleIndex           int
				Message             struct{ Text string }
				Locations           []struct{ PhysicalLocation place }
				PartialFingerprints map[string]string
			}
		}
	}
	read := func() {
		t.Helper()
		var out strings.Builder
		if err := SARIF(&out, r, "v1.2.3"); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(out.String()), &log); err != nil {
			t.Fatal(err)
		}
	}
	read()
	run := log.Runs[0]
	driver := run.Tool.Driver
	if log.Version != "2.1.0" || log.Schema != "https://json.schemastore.org/sarif-2.1.0.json" ||
		run.ColumnKind != "unicodeCodePoints" || driver.Name != "gokage" || driver.SemanticVersion != "1.2.3" {
		t.Errorf("wrong header: %+v", log)
	}
	if len(driver.Rules) != len(rule.All) {
		t.Fatalf("%d rules, want %d", len(driver.Rules), len(rule.All))
	}
	for i, x := range rule.All {
		got := driver.Rules[i]
		if got.ID != x.Name || got.HelpURI != x.Docs() || got.DefaultConfiguration.Level != string(x.Profile.Severity()) ||
			got.Properties.Tags[0] != x.Category || got.Properties.Tags[1] != string(x.Profile) {
			t.Errorf("rule %d: %+v", i, got)
		}
	}
	if want := "Return the error, handle it, or say in a comment why it does not matter. Suppress with `//gokage:ignore silent-error <reason>`."; driver.Rules[0].Help.Text != want {
		t.Errorf("help %q, want %q", driver.Rules[0].Help.Text, want)
	}
	for i, result := range run.Results {
		if driver.Rules[result.RuleIndex].ID != result.RuleID || result.PartialFingerprints["gokage/v1"] != r.Findings[i].Fingerprint() {
			t.Errorf("result %d: %+v", i, result)
		}
	}
	if want := "`f` is <bad> & old\nevidence: no caller\nfix: delete `f`\nlegit if: the API is frozen; then add `//gokage:ignore duplicate-body <reason>`"; run.Results[0].Message.Text != want {
		t.Errorf("message %q, want %q", run.Results[0].Message.Text, want)
	}
	where := func(i int) place { return log.Runs[0].Results[i].Locations[0].PhysicalLocation }
	if at := where(0); at.ArtifactLocation.URI != "a/a.go" || at.ArtifactLocation.URIBaseID != "%SRCROOT%" ||
		at.Region.StartLine != 4 || at.Region.StartColumn != 9 || at.Region.EndLine != 5 || at.Region.EndColumn != 10 {
		t.Errorf("place %+v", at)
	}
	if at := where(1); at.ArtifactLocation.URI != "go.mod" || at.Region.StartLine != 1 {
		t.Errorf("place without a location: %+v", at)
	}
	write(t, root, "go.work", "go 1.26\n")
	read()
	if at := where(1); at.ArtifactLocation.URI != "go.work" {
		t.Errorf("place without a location in a workspace: %+v", at)
	}
}
