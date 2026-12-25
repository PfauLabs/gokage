// Package suppress applies the comments that silence findings:
//
//	//gokage:ignore rule[,rule] reason
//	//gokage:ignore-file rule[,rule] reason
//
// The first covers the code it stands at, the second the whole file. A comment without a
// known rule or without a reason silences nothing, and a note says so.
package suppress

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/rule"
)

// Comment is one `//` or `/*` comment of a file, as the parser found it.
type Comment struct {
	// File is relative to the root, with forward slashes, as in diag.Location.
	File string
	// Line and Column are where the comment starts; columns count characters.
	Line, Column int
	// Text is the comment with its `//` or `/*`.
	Text string
	// Alone is set when no code comes before the comment on its line. Such a comment covers
	// the lines From to To: the declaration whose doc comment it belongs to, or else the next
	// line of code. Both are 0 when no code follows. Any other comment covers its own line.
	Alone    bool
	From, To int
}

// directive is a comment that silences findings.
type directive struct {
	comment Comment
	verb    string
	rules   []*rule.Rule
	used    map[*rule.Rule]bool
}

func (d *directive) covers(at diag.Location) bool {
	c := d.comment
	switch {
	case at.File != c.File:
		return false
	case d.verb == ignoreFile:
		return true
	case c.Alone:
		return c.From <= at.Line && at.Line <= c.To
	default:
		return at.Line == c.Line
	}
}

// Apply removes the findings that a comment silences, at their place or at one where they are
// declared, and counts them. It adds a note for every comment that does not work as written,
// and for every rule in one that silenced nothing although it is in ran, the rules of this run.
func Apply(r *diag.Report, comments []Comment, ran map[*rule.Rule]bool) {
	directives := map[string][]*directive{}
	var all []*directive
	for _, c := range comments {
		d, problem := parse(c)
		if problem != "" {
			r.Notes = append(r.Notes, note(c, problem))
		}
		if d != nil {
			directives[c.File] = append(directives[c.File], d)
			all = append(all, d)
		}
	}

	silenced := func(f *diag.Finding) bool {
		for _, at := range append([]diag.Location{f.At}, f.Declared...) {
			for _, d := range directives[at.File] {
				if d.covers(at) && slices.Contains(d.rules, f.Rule) {
					d.used[f.Rule] = true
					return true
				}
			}
		}
		return false
	}
	before := len(r.Findings)
	r.Findings = slices.DeleteFunc(r.Findings, silenced)
	r.Suppressed += before - len(r.Findings)

	for _, d := range all {
		var unused []string
		for _, x := range d.rules {
			if ran[x] && !d.used[x] {
				unused = append(unused, x.Name)
			}
		}
		if len(unused) > 0 {
			r.Notes = append(r.Notes, note(d.comment, fmt.Sprintf(
				"unused `%s %s`: nothing here is reported any more; remove it", d.verb, strings.Join(unused, ","))))
		}
	}
}

func note(c Comment, message string) diag.Note {
	text, _, _ := strings.Cut(c.Text, "\n")
	return diag.Note{Message: message, At: diag.Location{
		File: c.File, Line: c.Line, Column: c.Column,
		EndLine: c.Line, EndColumn: c.Column + utf8.RuneCountInString(strings.TrimSpace(text)),
	}}
}

const (
	ignore     = "//gokage:ignore"
	ignoreFile = "//gokage:ignore-file"
)

// nearMiss finds comments that were meant to silence something: a directive with a space after
// `//`, with capitals or in a block comment, or korsai's form with brackets.
var nearMiss = regexp.MustCompile(`(?i)^(?://|/\*)\s*gokage\s*[:-]\s*ignore(-file)?(?:\s*\[([^\]]*)\]|[\s:]|$)`)

// parse reads a comment. It returns nil for one that silences nothing, and the text of the note
// if it looks as if it should.
func parse(c Comment) (*directive, string) {
	text, _, _ := strings.Cut(c.Text, "\n")
	text = strings.TrimSpace(text)
	verb, rest := text, ""
	if i := strings.IndexFunc(text, unicode.IsSpace); i >= 0 {
		verb, rest = text[:i], text[i:]
	}
	if verb != ignore && verb != ignoreFile {
		return nil, explain(text, verb)
	}

	names, reason := splitRules(rest)
	if len(names) == 0 {
		return nil, fmt.Sprintf("`%s` names no rule and is ignored; write `%s <rule> <reason>`", verb, verb)
	}
	label := verb + " " + strings.Join(names, ",")
	d := &directive{comment: c, verb: verb, used: map[*rule.Rule]bool{}}
	var unknown []string
	for _, name := range names {
		if x, err := rule.ByName(name); err != nil {
			unknown = append(unknown, "`"+name+"`")
		} else if !slices.Contains(d.rules, x) {
			d.rules = append(d.rules, x)
		}
	}
	if len(unknown) > 0 {
		noun := "rule"
		if len(unknown) > 1 {
			noun = "rules"
		}
		return nil, fmt.Sprintf("`%s` names unknown %s %s and is ignored; write `%s <rule>[,<rule>] <reason>` with names from `gokage --help`",
			label, noun, strings.Join(unknown, ", "), verb)
	}
	// The output shows the comment with `<reason>` to fill in.
	if reason == "<reason>" || !strings.ContainsFunc(reason, isWordRune) {
		return nil, fmt.Sprintf("`%s` has no reason and is ignored; write `%s <reason>`", label, label)
	}
	return d, ""
}

// explain says what to write instead of a comment that is close to a directive, or "" if it is
// an ordinary comment.
func explain(text, verb string) string {
	m := nearMiss.FindStringSubmatch(text)
	if m == nil {
		if strings.HasPrefix(verb, "//gokage:") {
			return fmt.Sprintf("`%s` is no directive of gokage and is ignored; write `%s <rule> <reason>`", verb, ignore)
		}
		return ""
	}
	names, _ := splitRules(m[2])
	if m[2] == "" {
		names, _ = splitRules(text[len(m[0]):])
	}
	want := ignore
	if m[1] != "" {
		want = ignoreFile
	}
	rules := "<rule>"
	if len(names) > 0 {
		// A placeholder in documentation that shows the form.
		if strings.HasPrefix(names[0], "<") {
			return ""
		}
		known := !slices.ContainsFunc(names, func(name string) bool {
			_, err := rule.ByName(name)
			return err != nil
		})
		if known {
			rules = strings.Join(names, ",")
		}
	}
	return fmt.Sprintf("`%s` is not the form gokage reads and is ignored; write `%s %s <reason>`",
		strings.TrimRight(m[0], " \t:"), want, rules)
}

// splitRules splits "a,b reason" into the rule names and the reason. A space after a comma does
// not end the list, or `a, b reason` would silence only a, for the reason "b reason".
func splitRules(text string) (names []string, reason string) {
	rest := strings.TrimSpace(text)
	for more := true; more && rest != ""; {
		word := rest
		if i := strings.IndexFunc(rest, unicode.IsSpace); i >= 0 {
			word = rest[:i]
		}
		rest = strings.TrimSpace(rest[len(word):])
		more = strings.HasSuffix(word, ",")
		for name := range strings.SplitSeq(word, ",") {
			if name != "" {
				names = append(names, name)
			}
		}
	}
	return names, rest
}

func isWordRune(c rune) bool { return unicode.IsLetter(c) || unicode.IsDigit(c) }
