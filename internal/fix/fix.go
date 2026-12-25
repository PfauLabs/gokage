// Package fix repairs findings that need no judgement. It tries the edits in memory and
// writes the files once, when the project is known to compile with them.
package fix

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/check"
	"github.com/PfauLabs/gokage/internal/config"
	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/load"
)

// Options of a run.
type Options struct {
	Dir        string
	Rules      config.Selection
	Tags       []string
	DryRun     bool
	AllowDirty bool
}

// Outcome says what a run did.
type Outcome struct {
	// Fixed lists the repaired findings in the order they were found.
	Fixed []*diag.Finding
	// Failed counts findings whose repair did not compile.
	Failed int
	// Left counts the findings that need a person.
	Left int
	// Files lists the changed files, relative to the root.
	Files []string
}

// Run fixes what can be fixed in the project around o.Dir.
func Run(o Options) (*Outcome, error) {
	project, err := load.Open(o.Dir)
	if err != nil {
		return nil, err
	}
	if !o.DryRun && !o.AllowDirty {
		if err := requireClean(project.Root); err != nil {
			return nil, err
		}
	}
	f := &fixer{Options: o, project: project, before: map[string][]byte{}, now: load.Overlay{}}
	out := &Outcome{}
	// Code that dies with the code just deleted is found in the next round. Every round but the
	// last deletes something, so there is an end.
	for {
		r, res, err := check.RunOverlay(project, o.Rules, o.Tags, f.now)
		if err != nil {
			return nil, err
		}
		f.names = res.PackageNames
		var todo []*diag.Finding
		for _, x := range r.Findings {
			if len(x.Edits) > 0 {
				todo = append(todo, x)
			}
		}
		out.Left = len(r.Findings) - len(todo)
		fixed, next, err := f.attempt(nil, todo)
		if err != nil {
			return nil, err
		}
		if len(fixed) == 0 {
			out.Failed = len(todo)
			break
		}
		f.now = next
		out.Fixed = append(out.Fixed, fixed...)
	}
	if len(out.Fixed) == 0 {
		return out, nil
	}
	// The go command has the last word: it rejects a few programs that the checker accepts.
	if err := f.build(); err != nil {
		return nil, fmt.Errorf("nothing was changed, because the project does not build with the fixes: %w", err)
	}
	for name := range f.now {
		rel, err := filepath.Rel(project.Root, name)
		if err != nil {
			return nil, fmt.Errorf("fix %s: %w", name, err)
		}
		out.Files = append(out.Files, filepath.ToSlash(rel))
	}
	slices.Sort(out.Files)
	if o.DryRun {
		return out, nil
	}
	return out, f.write()
}

type fixer struct {
	Options
	project *load.Project
	// before holds the files as they were read, now as they shall be.
	before map[string][]byte
	now    load.Overlay
	names  map[string]string
}

// attempt adds fixes to those that are known to work together. It gives all that work, and
// the files with them. When a set does not compile, each half is tried alone.
func (f *fixer) attempt(kept, todo []*diag.Finding) ([]*diag.Finding, load.Overlay, error) {
	all := slices.Concat(kept, todo)
	next, err := f.apply(all)
	if err != nil || len(todo) == 0 {
		return kept, next, err
	}
	_, err = f.project.Load(f.Tags, next)
	var broken *load.BuildError
	switch {
	case err == nil:
		return all, next, nil
	case !errors.As(err, &broken):
		return nil, nil, err
	case len(todo) == 1:
		return f.attempt(kept, nil)
	}
	half := len(todo) / 2
	kept, _, err = f.attempt(kept, todo[:half])
	if err != nil {
		return nil, nil, err
	}
	return f.attempt(kept, todo[half:])
}

// apply gives the overlay with the edits of the findings.
func (f *fixer) apply(todo []*diag.Finding) (load.Overlay, error) {
	edits := map[string][]diag.Edit{}
	for _, x := range todo {
		for _, e := range x.Edits {
			name := filepath.Join(f.project.Root, filepath.FromSlash(e.File))
			edits[name] = append(edits[name], e)
		}
	}
	next := maps.Clone(f.now)
	for name, list := range edits {
		text, ok := f.now[name]
		if !ok {
			var err error
			if text, err = os.ReadFile(name); err != nil {
				return nil, fmt.Errorf("fix: %w", err)
			}
			f.before[name] = text
		}
		edited, err := edit(text, list)
		if err != nil {
			return nil, fmt.Errorf("fix %s: %w", name, err)
		}
		next[name] = f.dropImports(text, edited)
	}
	return next, nil
}

// edit applies the edits to a file. Edits inside another one go with it.
func edit(text []byte, list []diag.Edit) ([]byte, error) {
	slices.SortFunc(list, func(a, b diag.Edit) int { return a.Start - b.Start })
	var out []byte
	at := 0
	for _, e := range list {
		if e.Start < 0 || e.End > len(text) || e.Start > e.End {
			return nil, errors.New("the file changed while gokage was reading it")
		}
		if e.Start < at {
			continue
		}
		out = append(append(out, text[at:e.Start]...), e.New...)
		at = e.End
	}
	return append(out, text[at:]...), nil
}

// dropImports removes the imports that only the deleted code used, and formats the file if it
// was formatted before.
func (f *fixer) dropImports(before, after []byte) []byte {
	old, _, err := parse(before)
	if err != nil {
		return after // the check of the project says more
	}
	file, fset, err := parse(after)
	if err != nil {
		return after
	}
	was, is := usedNames(old), usedNames(file)
	var cuts []diag.Edit
	for _, d := range file.Decls {
		group, ok := d.(*ast.GenDecl)
		if !ok || group.Tok != token.IMPORT {
			continue
		}
		gone := 0
		for _, spec := range group.Specs {
			spec := spec.(*ast.ImportSpec)
			name := f.importName(spec)
			embeds := name == "_" && spec.Path.Value == `"embed"` && bytes.Contains(before, embedDirective) && !bytes.Contains(after, embedDirective)
			if !embeds && (name == "_" || name == "." || is[name] || !was[name]) {
				continue
			}
			gone++
			cuts = append(cuts, wholeLine(after, fset, spec.Pos(), spec.End()))
		}
		if gone == len(group.Specs) && gone > 0 {
			cuts = append(cuts[:len(cuts)-gone], wholeLine(after, fset, group.Pos(), group.End()))
		}
	}
	out, err := edit(after, cuts)
	if err != nil {
		return after
	}
	// gofmt writes "\n", so files with "\r\n" go through it without the "\r" and get it back.
	unix, windows := []byte("\n"), []byte("\r\n")
	crlf := bytes.Count(before, windows)
	if crlf > 0 && crlf != bytes.Count(before, unix) {
		return out // both kinds: gofmt has not seen this file
	}
	lf := func(text []byte) []byte { return bytes.ReplaceAll(text, windows, unix) }
	if tidy, err := format.Source(lf(before)); err != nil || !bytes.Equal(tidy, lf(before)) {
		return out
	}
	tidy, err := format.Source(lf(out))
	if err != nil {
		return out
	}
	if crlf > 0 {
		return bytes.ReplaceAll(tidy, unix, windows)
	}
	return tidy
}

var embedDirective = []byte("//go:embed ")

func parse(text []byte) (*ast.File, *token.FileSet, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", text, parser.ParseComments|parser.SkipObjectResolution)
	return file, fset, err
}

func (f *fixer) importName(spec *ast.ImportSpec) string {
	if spec.Name != nil {
		return spec.Name.Name
	}
	path := strings.Trim(spec.Path.Value, "`\"")
	if name := f.names[path]; name != "" {
		return name
	}
	return path[strings.LastIndexByte(path, '/')+1:]
}

// usedNames collects the X of every `X.Sel`.
func usedNames(file *ast.File) map[string]bool {
	names := map[string]bool{}
	ast.Inspect(file, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if x, ok := sel.X.(*ast.Ident); ok {
				names[x.Name] = true
			}
		}
		return true
	})
	return names
}

func wholeLine(text []byte, fset *token.FileSet, from, to token.Pos) diag.Edit {
	start, end := fset.Position(from).Offset, fset.Position(to).Offset
	for start > 0 && text[start-1] != '\n' {
		start--
	}
	for end < len(text) && text[end] != '\n' {
		end++
	}
	return diag.Edit{Start: start, End: min(end+1, len(text))}
}

// build runs `go build` and `go vet` on the project as it shall be.
func (f *fixer) build() error {
	dir, err := os.MkdirTemp("", "gokage-fix-")
	if err != nil {
		return fmt.Errorf("fix: %w", err)
	}
	defer os.RemoveAll(dir)
	replace := map[string]string{}
	for i, name := range slices.Sorted(maps.Keys(f.now)) {
		tmp := filepath.Join(dir, fmt.Sprintf("%d.go", i))
		if err := os.WriteFile(tmp, f.now[name], 0o600); err != nil {
			return fmt.Errorf("fix: %w", err)
		}
		replace[name] = tmp
	}
	overlay, err := json.Marshal(map[string]any{"Replace": replace})
	if err != nil {
		return fmt.Errorf("fix: %w", err)
	}
	file := filepath.Join(dir, "overlay.json")
	if err := os.WriteFile(file, overlay, 0o600); err != nil {
		return fmt.Errorf("fix: %w", err)
	}
	return f.project.Compile(f.Tags, file)
}

// write replaces the files, if nobody changed them in the meantime.
func (f *fixer) write() error {
	names := slices.Sorted(maps.Keys(f.now))
	for _, name := range names {
		text, err := os.ReadFile(name)
		if err != nil {
			return fmt.Errorf("fix: %w", err)
		}
		if !bytes.Equal(text, f.before[name]) {
			return fmt.Errorf("nothing was changed, because %s changed while gokage was working; run it again", name)
		}
	}
	for _, name := range names {
		info, err := os.Stat(name)
		if err != nil {
			return fmt.Errorf("fix: %w", err)
		}
		if err := os.WriteFile(name, f.now[name], info.Mode()); err != nil {
			return fmt.Errorf("fix: %w", err)
		}
	}
	return nil
}

// requireClean makes sure that the user can see and undo what gokage changes.
func requireClean(root string) error {
	cmd := exec.Command("git", "status", "--porcelain", "--", ".")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return errors.New("cannot tell whether the work tree is clean (is this a git repository?); pass --allow-dirty to change files anyway")
	}
	if len(bytes.TrimSpace(out)) > 0 {
		return errors.New("the work tree has uncommitted changes; commit them or pass --allow-dirty")
	}
	return nil
}
