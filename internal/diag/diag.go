// Package diag defines what a rule reports.
package diag

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/rule"
)

// Location is a range of source text. Lines and columns count from 1; columns count
// characters, not bytes. File is relative to the root of the module or workspace, with
// forward slashes. The end is the point after the last character.
type Location struct {
	File                             string
	Line, Column, EndLine, EndColumn int
}

// Compare orders locations by file and position.
func (l Location) Compare(o Location) int {
	return cmp.Or(cmp.Compare(l.File, o.File), cmp.Compare(l.Line, o.Line), cmp.Compare(l.Column, o.Column),
		cmp.Compare(l.EndLine, o.EndLine), cmp.Compare(l.EndColumn, o.EndColumn))
}

// Finding is one problem.
type Finding struct {
	Rule *rule.Rule
	// Key names the code involved by symbols, without line numbers. Together with the rule it
	// identifies the finding in a baseline, so it must be unique per rule.
	Key     string
	Message string
	At      Location
	// Evidence holds the facts behind the finding.
	Evidence []string
	// Fix is the change the finding asks for, naming the code involved.
	Fix string
	// LegitIf says when the code is fine as it is. The output adds the comment that says so.
	LegitIf string
	// Declared lists other places where a suppression silences the finding too.
	Declared []Location
	// Edits are the changes `gokage fix` makes; empty when the fix needs a person.
	Edits []Edit
}

// Edit deletes the bytes from Start to End of a file.
type Edit struct {
	File       string
	Start, End int
}

// Fingerprint identifies the finding across edits that move lines.
func (f *Finding) Fingerprint() string {
	sum := sha256.Sum256([]byte(f.Rule.Name + "\x00" + f.Key))
	return hex.EncodeToString(sum[:8])
}

// Suppression is the comment that silences the finding, as the file it stands in wants it.
func (f *Finding) Suppression() string {
	text := f.Rule.Suppression()
	switch ext := path.Ext(f.At.File); ext {
	case ".go", ".s", "":
		return text
	case ".md", ".mdx":
		return "<!-- " + strings.TrimPrefix(text, "//") + " -->"
	}
	return "# " + strings.TrimPrefix(text, "//")
}

// Note is a remark that is not a finding and never fails the run.
type Note struct {
	Message string
	// At is empty when the note is about the whole run.
	At Location
}

// Report is the outcome of a run.
type Report struct {
	// Root is the absolute path that locations are relative to.
	Root string
	// Config names the build configuration that was checked, such as "darwin/arm64, tags: foo".
	Config     string
	Findings   []*Finding
	Notes      []Note
	Suppressed int
	Baselined  int
	// Preexisting counts the findings that --since hides, and Since is its revision.
	Preexisting int
	Since       string
}

// Sort puts findings in rule order, then by place and key, and notes by place.
func (r *Report) Sort() {
	order := map[*rule.Rule]int{}
	for i, x := range rule.All {
		order[x] = i
	}
	slices.SortFunc(r.Findings, func(a, b *Finding) int {
		return cmp.Or(cmp.Compare(order[a.Rule], order[b.Rule]), a.At.Compare(b.At), cmp.Compare(a.Key, b.Key))
	})
	slices.SortFunc(r.Notes, func(a, b Note) int { return cmp.Or(a.At.Compare(b.At), cmp.Compare(a.Message, b.Message)) })
}

// Counted is n and the noun in the right number, such as "1 finding" or "2 files".
func Counted(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
