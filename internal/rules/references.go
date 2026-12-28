package rules

import (
	"fmt"
	"slices"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/program"
)

// phantomReference reports names in comments that lead nowhere: neither the place that they speak of nor any
// other code of the project has them.
func phantomReference(c *context) []*diag.Finding {
	packages := map[string]bool{}
	for _, pkg := range c.Sorted() {
		packages[pkg.Name] = true
	}
	var out []*diag.Finding
	seen := map[string]bool{}
	for _, pkg := range c.Sorted() {
		for i := range pkg.References {
			r := &pkg.References[i]
			key := pkg.Path + " " + r.Text
			if seen[key] || r.Package != "" && !packages[r.Package] || !maintained(pkg, r.Pos.File) || !c.missing(r.Name) {
				continue
			}
			seen[key] = true
			f := &diag.Finding{
				Key: key, At: program.Place(pkg, r.Pos),
				Message:  fmt.Sprintf("the comment speaks of `%s`, which does not exist", r.Text),
				Evidence: []string{fmt.Sprintf("no code of the project has the name `%s`", r.Name)},
				Fix:      fmt.Sprintf("name what does the job of `%s` today, or delete the sentence", r.Text),
				LegitIf:  fmt.Sprintf("`%s` belongs to another program or another version", r.Text),
			}
			switch {
			case r.Documents != "":
				f.Message = fmt.Sprintf("the comment of `%s` begins with `%s`, which does not exist", r.Documents, r.Text)
				f.Fix = fmt.Sprintf("begin with `%s`, and check that the rest still holds", r.Documents)
				f.LegitIf = fmt.Sprintf("`%s` is a name from another program", r.Text)
			case r.Package != "":
				f.Evidence = append(f.Evidence, fmt.Sprintf("the package `%s` is there, without it", r.Package))
			case r.Owner != "":
				f.Evidence = append(f.Evidence, fmt.Sprintf("the type `%s` is there, without it", r.Owner))
			}
			out = append(out, f)
		}
	}
	return out
}

func (c *context) missing(name string) bool {
	_, found := slices.BinarySearch(c.Offered().Missing, name)
	return found
}
