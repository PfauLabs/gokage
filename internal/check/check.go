// Package check runs gokage on a directory: it loads the project, applies the rules and hides
// what the project asked to hide.
package check

import (
	"bytes"
	"fmt"
	"slices"

	"github.com/BurntSushi/toml"

	"github.com/PfauLabs/gokage/internal/config"
	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/load"
	"github.com/PfauLabs/gokage/internal/program"
	"github.com/PfauLabs/gokage/internal/rule"
	"github.com/PfauLabs/gokage/internal/rules"
	"github.com/PfauLabs/gokage/internal/suppress"
	"github.com/PfauLabs/gokage/models"
)

// Run checks the module or workspace around dir. Tags given here replace those of the
// configuration file.
func Run(dir string, selection config.Selection, tags []string) (*diag.Report, error) {
	r, _, err := RunOverlay(dir, selection, tags, nil)
	return r, err
}

// RunOverlay checks the project as it would be with other contents of some files.
func RunOverlay(dir string, selection config.Selection, tags []string, overlay load.Overlay) (*diag.Report, *load.Result, error) {
	root, err := load.Root(dir)
	if err != nil {
		return nil, nil, err
	}
	conf, err := config.Load(root)
	if err != nil {
		return nil, nil, err
	}
	selected, err := config.Selected(selection, conf)
	if err != nil {
		return nil, nil, err
	}
	known, err := decodeModels(conf.Models)
	if err != nil {
		return nil, nil, err
	}
	if len(tags) == 0 {
		tags = conf.Tags
	}
	res, err := load.Load(dir, tags, overlay)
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

	r := &diag.Report{Root: res.Root, Config: res.Config, Findings: rules.Run(prog, known, selected)}
	r.Findings = slices.DeleteFunc(r.Findings, func(f *diag.Finding) bool { return conf.Excluded(f.Rule, f.At.File) })
	ran := map[*rule.Rule]bool{}
	for _, x := range selected {
		ran[x] = true
	}
	suppress.Apply(r, comments(res.Program, conf), ran)
	if ran[rule.UnwiredCode] && conf.Public.Mode == "auto" {
		r.Notes = append(r.Notes, spared(prog)...)
	}
	r.Sort()
	return r, res, nil
}

// decodeModels turns the `[models]` table of the configuration into models.
func decodeModels(raw map[string]any) (*models.Models, error) {
	var own models.Models
	if len(raw) > 0 {
		var buf bytes.Buffer
		if err := toml.NewEncoder(&buf).Encode(raw); err != nil {
			return nil, fmt.Errorf("%s: [models]: %w", config.FileName, err)
		}
		meta, err := toml.Decode(buf.String(), &own)
		if err != nil {
			return nil, fmt.Errorf("%s: [models]: %w", config.FileName, err)
		}
		if unknown := meta.Undecoded(); len(unknown) > 0 {
			return nil, fmt.Errorf("%s: unknown key `models.%s`", config.FileName, unknown[0])
		}
	}
	return models.Load(own)
}

func comments(p *facts.Program, conf *config.Config) []suppress.Comment {
	var out []suppress.Comment
	for _, pkg := range p.Packages {
		for _, f := range pkg.Files {
			if f.Generated || conf.ExcludePaths.Match(f.Path) {
				continue
			}
			for _, c := range f.Comments {
				out = append(out, suppress.Comment{File: f.Path, Line: c.Line, Column: c.Column, Text: c.Text, Alone: c.Alone, From: c.From, To: c.To})
			}
		}
	}
	return out
}

// spared says how much exported code was left alone because other modules may use it.
func spared(p *program.Program) []diag.Note {
	var notes []diag.Note
	for _, m := range p.Modules {
		if n := rules.UnusedPublic(p, m.Path); n > 0 {
			notes = append(notes, diag.Note{Message: fmt.Sprintf("no code of this project uses %s of `%s`, which is not reported, because other modules can import it; if none does, set `public = \"none\"` under `[api]` in %s to see them",
				diag.Counted(n, "exported symbol"), m.Path, config.FileName)})
		}
	}
	return notes
}
