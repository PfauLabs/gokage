package rules

import (
	"fmt"
	"slices"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
	"github.com/PfauLabs/gokage/models"
)

// phantomSetting reports variables in examples of an environment that nothing in the project or its
// dependencies knows.
func phantomSetting(c *context) []*diag.Finding {
	variables := c.callsAny(c.models.Config.EnvSweeps) // a library makes up their names
	var out []*diag.Finding
	for _, o := range c.Offered().Offers {
		if o.Kind == facts.OfferVariable && !(o.Similar && variables) {
			f := phantom(&o, o.Name)
			f.Message = fmt.Sprintf("`%s` offers the variable `%s`, which nothing reads", o.At[0].Path, o.Name)
			f.Evidence = []string{"no code, script or other file of the project has the name, and no dependency"}
			f.Fix = fmt.Sprintf("read `%s` where it should take effect, or delete it from the example", o.Name)
			f.LegitIf = fmt.Sprintf("another program reads `%s` from this environment", o.Name)
			out = append(out, withOthers(f, &o))
		}
	}
	return out
}

// phantomCommand reports commands in the documentation that name a package or a target which is not there.
func phantomCommand(c *context) []*diag.Finding {
	var out []*diag.Finding
	for _, o := range c.Offered().Offers {
		f := phantom(&o, o.Command+" "+o.Name)
		f.Evidence = []string{"the command ends with an error for everybody who follows the text"}
		switch {
		case o.Kind == facts.OfferTarget:
			f.Message = fmt.Sprintf("the documentation says `make %s`, and no makefile has this target", o.Name)
			f.Fix = "name the target that does this today, delete the example, or add the target"
			f.LegitIf = "the makefile comes from somewhere else"
		case o.Kind == facts.OfferPackage:
			what := "package"
			if o.Command == "go install" || o.Command == "go run" {
				what = "command"
			}
			f.Message = fmt.Sprintf("the documentation says `%s %s`, and there is no such %s", o.Command, o.Name, what)
			f.Fix = "write the path that the package has today, or delete the example"
			f.LegitIf = "the package comes from somewhere else"
		default:
			continue
		}
		out = append(out, withOthers(f, &o))
	}
	return out
}

// phantomExample reports Go code in the documentation that does not compile, because the package of the
// project has no such name or is not there.
func phantomExample(c *context) []*diag.Finding {
	var out []*diag.Finding
	for _, o := range c.Offered().Offers {
		f := phantom(&o, o.Command+" "+o.Name)
		switch o.Kind {
		case facts.OfferExample:
			f.Message = fmt.Sprintf("the example uses `%s`, which the package does not have", o.Name)
			f.Evidence = []string{fmt.Sprintf("no file of `%s` declares the name", c.Short(o.Command)), "whoever copies the example gets code that does not compile"}
			f.Fix = "show what the package has today, or bring the name back"
		case facts.OfferImport:
			f.Message = fmt.Sprintf("the example imports `%s`, and there is no such package", o.Name)
			f.Evidence = []string{"whoever copies the example gets code that does not compile"}
			f.Fix = "write the path that the package has today, or delete the example"
		default:
			continue
		}
		f.LegitIf = "the text is about another version"
		out = append(out, withOthers(f, &o))
	}
	return out
}

func phantom(o *facts.Offer, key string) *diag.Finding {
	at := o.At[0]
	return &diag.Finding{Key: key, At: diag.Location{File: at.Path, Line: at.Line, Column: at.Column, EndLine: at.Line, EndColumn: at.EndCol}}
}

func withOthers(f *diag.Finding, o *facts.Offer) *diag.Finding {
	if more := others(o.At); more != "" {
		f.Evidence = append(f.Evidence, more)
	}
	return f
}

// callsAny tells whether the project calls one of some library functions.
func (c *context) callsAny(patterns []string) bool {
	return slices.ContainsFunc(c.Sorted(), func(pkg *program.Package) bool {
		return slices.ContainsFunc(pkg.Foreign, func(name string) bool { return models.Match(patterns, name) })
	})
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
