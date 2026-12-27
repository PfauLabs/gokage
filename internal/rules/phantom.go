package rules

import (
	"fmt"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/models"
)

// phantomSetting reports flags in the documentation and variables in examples of an environment that
// nothing in the project or its dependencies knows.
func phantomSetting(c *context) []*diag.Finding {
	variables, flags := false, false // whether a library makes up their names
	for _, pkg := range c.Packages {
		for _, name := range pkg.Foreign {
			variables = variables || models.Match(c.models.Config.EnvSweeps, name)
			flags = flags || models.Match(c.models.Config.FlagNamers, name)
		}
	}
	var out []*diag.Finding
	for _, o := range c.Offered().Offers {
		if o.Similar && (o.Flag && flags || !o.Flag && variables) {
			continue
		}
		at := o.At[0]
		f := &diag.Finding{
			Key: o.Name, At: diag.Location{File: at.Path, Line: at.Line, Column: at.Column, EndLine: at.Line, EndColumn: at.EndCol},
			Message:  fmt.Sprintf("`%s` offers the variable `%s`, which nothing reads", at.Path, o.Name),
			Evidence: []string{"no code, script or other file of the project has the name, and no dependency"},
			Fix:      fmt.Sprintf("read `%s` where it should take effect, or delete it from the example", o.Name),
			LegitIf:  fmt.Sprintf("another program reads `%s` from this environment", o.Name),
		}
		if o.Flag {
			f.Key = o.Command + " --" + o.Name
			f.Message = fmt.Sprintf("the documentation calls `%s` with `--%s`, a flag that no code knows", o.Command, o.Name)
			f.Evidence[0] = "no Go file of the project or of a dependency has the name"
			f.Fix = fmt.Sprintf("name the flag that `%s` has today, delete the example, or add `--%s`", o.Command, o.Name)
			f.LegitIf = fmt.Sprintf("the text is about another version of `%s`", o.Command)
		}
		if more := others(o.At); more != "" {
			f.Evidence = append(f.Evidence, more)
		}
		out = append(out, f)
	}
	return out
}

// others names the second place and counts the rest.
func others(at []facts.Place) string {
	if len(at) < 2 {
		return ""
	}
	text := fmt.Sprintf("it also stands at `%s:%d`", at[1].Path, at[1].Line)
	if len(at) > 2 {
		text += fmt.Sprintf(" and in %s more", diag.Counted(len(at)-2, "place"))
	}
	return text
}
