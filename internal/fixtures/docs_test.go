package fixtures

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/PfauLabs/gokage/internal/check"
	"github.com/PfauLabs/gokage/internal/cli"
	"github.com/PfauLabs/gokage/internal/config"
	"github.com/PfauLabs/gokage/internal/rule"
	"github.com/PfauLabs/gokage/models"
)

const docs = "../../docs"

// TestRulePages compares the head of each page with the rule table, and its example with the
// output of the fixtures, so that a changed message changes the page.
func TestRulePages(t *testing.T) {
	outputs := expectedOutputs(t)
	for _, r := range rule.All {
		t.Run(r.Name, func(t *testing.T) {
			page := read(t, filepath.Join(docs, "rules", r.Name+".md"))
			head := fmt.Sprintf("# `%s`\n\n**Profile:** %s · **Severity:** %s · **Category:** %s\n\n", r.Name, r.Profile, r.Profile.Severity(), r.Category)
			if !strings.HasPrefix(page, head) {
				t.Errorf("the page does not start with\n%s", head)
			}
			if !strings.Contains(page, "\n"+r.Suppression()+"\n") {
				t.Errorf("the page does not show `%s`", r.Suppression())
			}
			from := 0
			for _, title := range []string{"What it catches", "Example", "How to fix", "What is left alone and limits", "When the finding is wrong"} {
				i := strings.Index(page, "\n## "+title+"\n")
				if i < from {
					t.Errorf("section %q is missing or in the wrong place", title)
					continue
				}
				from = i
			}
			examples := 0
			for _, block := range textBlocks(page) {
				examples++
				if !strings.HasPrefix(block, fmt.Sprintf("%s[%s]: ", r.Profile.Severity(), r.Name)) {
					t.Errorf("this example is not about the rule:\n%s", block)
				}
				if !slices.ContainsFunc(outputs, func(o string) bool { return strings.Contains(o, block) }) {
					t.Errorf("no fixture gives this example:\n%s", block)
				}
			}
			if examples == 0 {
				t.Error("the page has no example output")
			}
		})
	}
	pages, err := os.ReadDir(filepath.Join(docs, "rules"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pages {
		if _, err := rule.ByName(strings.TrimSuffix(p.Name(), ".md")); err != nil {
			t.Errorf("%s: %v", p.Name(), err)
		}
	}
}

// TestRuleTables compares the tables of docs/rules.md with the rule table.
func TestRuleTables(t *testing.T) {
	page := read(t, filepath.Join(docs, "rules.md"))
	for _, p := range rule.Profiles {
		_, section, ok := strings.Cut(page, fmt.Sprintf("\n## `%s`\n", p))
		if !ok {
			t.Errorf("no section for %s", p)
			continue
		}
		section, _, _ = strings.Cut(section, "\n## ")
		var got, want []string
		for line := range strings.Lines(section) {
			if strings.HasPrefix(line, "| [") {
				got = append(got, strings.TrimSpace(line))
			}
		}
		for _, r := range rule.All {
			if r.Profile == p {
				fix := " "
				if r.Fixable {
					fix = " Yes "
				}
				want = append(want, fmt.Sprintf("| [`%s`](rules/%s.md) |%s| %s |", r.Name, r.Name, fix, r.Summary))
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("the table of %s should be\n%s", p, strings.Join(want, "\n"))
		}
	}
}

// textBlocks gives the content of each ```text block.
func textBlocks(page string) []string {
	var blocks []string
	for i, part := range strings.Split(page, "\n```text\n") {
		if i > 0 {
			block, _, _ := strings.Cut(part, "\n```")
			blocks = append(blocks, block)
		}
	}
	return blocks
}

func expectedOutputs(t *testing.T) []string {
	t.Helper()
	names, err := filepath.Glob("testdata/*/*/expected.txt")
	if err != nil {
		t.Fatal(err)
	}
	outputs := make([]string, len(names))
	for i, name := range names {
		outputs[i] = read(t, name)
	}
	return outputs
}

// TestConfigurationPage runs gokage with each example of a gokage.toml, and looks for flags
// and models that the page does not mention.
func TestConfigurationPage(t *testing.T) {
	page := read(t, filepath.Join(docs, "configuration.md"))
	examples := 0
	for i, part := range strings.Split(page, "\n```toml\n") {
		if i == 0 {
			continue
		}
		examples++
		example, _, _ := strings.Cut(part, "\n```")
		dir := t.TempDir()
		writeFile(t, filepath.Join(dir, "go.mod"), "module example.com/m\n\ngo 1.24\n")
		writeFile(t, filepath.Join(dir, "main.go"), "package main\n\nfunc main() {}\n")
		writeFile(t, filepath.Join(dir, "gokage.toml"), example)
		if _, err := check.Run(dir, config.Selection{Profiles: rule.Profiles}, nil); err != nil {
			t.Errorf("%v\n%s", err, example)
		}
	}
	if examples == 0 {
		t.Error("no examples")
	}

	for word := range strings.FieldsSeq(cli.Usage()) {
		if flag := strings.Trim(word, "[],."); strings.HasPrefix(flag, "-") && len(flag) > 1 && !strings.Contains(page, "`"+flag) {
			t.Errorf("the page does not mention %s", flag)
		}
	}
	tables := reflect.TypeFor[models.Models]()
	for table := range tables.Fields() {
		for field := range table.Type.Fields() {
			key := table.Tag.Get("toml") + "." + field.Tag.Get("toml")
			if !strings.Contains(page, "| `"+key+"` |") {
				t.Errorf("the page does not mention the model %s", key)
			}
		}
	}
}
