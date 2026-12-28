// Package check runs gokage on a directory: it loads the project, applies the rules and hides
// what the project asked to hide.
package check

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/config"
	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/load"
	"github.com/PfauLabs/gokage/internal/program"
	"github.com/PfauLabs/gokage/internal/revision"
	"github.com/PfauLabs/gokage/internal/rule"
	"github.com/PfauLabs/gokage/internal/rules"
	"github.com/PfauLabs/gokage/internal/suppress"
	"github.com/PfauLabs/gokage/models"
)

// Run checks the module or workspace around dir. Tags given here replace those of the
// configuration file.
func Run(dir string, selection config.Selection, tags []string) (*diag.Report, error) {
	project, err := load.Open(dir)
	if err != nil {
		return nil, err
	}
	r, _, err := RunOverlay(project, selection, tags, nil)
	return r, err
}

// Known gives the fingerprints of the findings that the project at root had at base, by its
// configuration of today: a rule that has just been turned on has old findings too.
func Known(base *revision.Base, root string, selection config.Selection, tags []string) (known map[string]bool, err error) {
	temp, err := os.MkdirTemp("", "gokage-since-")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(temp)) }()
	dir, err := base.CheckOut(root, temp)
	if err != nil {
		return nil, err
	}
	if !isProject(dir) {
		return nil, nil // the project is new
	}
	conf, err := config.Load(root)
	if err != nil {
		return nil, err
	}
	project, err := load.Open(dir)
	if err != nil {
		return nil, err
	}
	if project.Root != dir {
		return nil, fmt.Errorf("the older state would be checked with %s; unset GOWORK", project.Root)
	}
	r, _, err := run(project, conf, selection, tags, nil)
	if err != nil {
		return nil, fmt.Errorf("the project cannot be checked as it was then: %s",
			strings.ReplaceAll(err.Error(), dir+string(filepath.Separator), ""))
	}
	known = map[string]bool{}
	for _, f := range r.Findings {
		known[f.Fingerprint()] = true
	}
	return known, nil
}

func isProject(dir string) bool {
	for _, name := range []string{"go.mod", "go.work"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			return true
		}
	}
	return false
}

// RunOverlay checks the project as it would be with other contents of some files.
func RunOverlay(project *load.Project, selection config.Selection, tags []string, overlay load.Overlay) (*diag.Report, *load.Result, error) {
	conf, err := config.Load(project.Root)
	if err != nil {
		return nil, nil, err
	}
	return run(project, conf, selection, tags, overlay)
}

func run(project *load.Project, conf *config.Config, selection config.Selection, tags []string, overlay load.Overlay) (*diag.Report, *load.Result, error) {
	selected, err := config.Selected(selection, conf)
	if err != nil {
		return nil, nil, err
	}
	known, err := models.Load(conf.Models)
	if err != nil {
		return nil, nil, err
	}
	if len(tags) == 0 {
		tags = conf.Tags
	}
	res, err := project.Load(tags, overlay)
	if err != nil {
		return nil, nil, err
	}
	for _, p := range res.Program.Packages {
		for i := range p.Files {
			if conf.Generated.Match(p.Files[i].Path) {
				p.Files[i].Generated = true
			}
		}
	}
	prog := program.New(res.Program)
	prog.MarkPublic(program.API{Mode: conf.Public.Mode, Listed: conf.Public.Patterns.Match})

	findings, left := rules.Run(prog, known, selected)
	r := &diag.Report{Root: project.Root, Config: res.Config, Findings: findings, Notes: spared(prog, left)}
	r.Findings = slices.DeleteFunc(r.Findings, func(f *diag.Finding) bool { return conf.Excluded(f.Rule, f.At.File) })
	ran := map[*rule.Rule]bool{}
	for _, x := range selected {
		ran[x] = true
	}
	texts := comments(res.Program, conf)
	if ran[rule.PhantomSetting] || ran[rule.PhantomCommand] || ran[rule.PhantomExample] {
		for _, c := range res.Program.Offered().Comments {
			texts = append(texts, suppress.Comment{File: c.Path, Comment: c.Comment})
		}
	}
	suppress.Apply(r, texts, ran)
	r.Sort()
	return r, res, nil
}

func comments(p *facts.Program, conf *config.Config) []suppress.Comment {
	var out []suppress.Comment
	for _, pkg := range p.Packages {
		for _, f := range pkg.Files {
			if f.Generated || conf.ExcludePaths.Match(f.Path) {
				continue
			}
			for _, c := range f.Comments {
				out = append(out, suppress.Comment{File: f.Path, Comment: c})
			}
		}
	}
	return out
}

// spared says which code was left alone because other modules may use it.
func spared(p *program.Program, names map[string][]string) []diag.Note {
	var notes []diag.Note
	for _, m := range p.Modules {
		if all := names[m.Path]; len(all) > 0 {
			some := all[:min(len(all), 3)]
			notes = append(notes, diag.Note{Message: fmt.Sprintf("other modules can import `%s`, so gokage leaves out %s of unwired-code on exported names, such as `%s`; if none does, set `public = \"none\"` under `[api]` in %s to see them",
				m.Path, diag.Counted(len(all), "finding"), strings.Join(some, "`, `"), config.FileName)})
		}
	}
	return notes
}
