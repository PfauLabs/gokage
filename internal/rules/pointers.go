package rules

import (
	"fmt"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
	"github.com/PfauLabs/gokage/models"
)

// printedPointer reports pointers to simple values in calls that print their arguments, of a
// library or through functions of the project.
func printedPointer(c *context) []*diag.Finding {
	prints := c.printers()
	var out []*diag.Finding
	for _, pkg := range c.Sorted() {
		for i := range pkg.Shown {
			s := &pkg.Shown[i]
			if s.Explained || !maintained(pkg, s.Pos.File) {
				continue
			}
			callee, end := s.Callee, s.Callee
			if s.Func != facts.None {
				id := pkg.ID(s.Func)
				callee, end = c.Display(id), prints[id]
			} else if !models.Match(c.models.Printing.Printers, s.Callee) {
				continue
			}
			if end == "" {
				continue
			}
			f := &diag.Finding{
				Key: fmt.Sprintf("%s %s %s", holder(pkg, s.From), s.Callee, s.Code), At: program.Place(pkg, s.Pos),
				Message:  fmt.Sprintf("`%s` prints the address in `%s` and not the value", callee, s.Code),
				Evidence: []string{fmt.Sprintf("`%s` is a pointer to `%s`, which comes out as 0xc000012345, or as <nil>", s.Code, c.Short(s.Type))},
				Fix:      fmt.Sprintf("check `%s` for nil, and pass `*%s`", s.Code, s.Code),
				LegitIf:  "the address is meant",
			}
			if end != s.Callee {
				f.Evidence = append(f.Evidence, fmt.Sprintf("`%s` hands its arguments on to `%s`", callee, end))
			}
			out = append(out, f)
		}
	}
	return numbered(out)
}

// printers finds the functions of the project that hand their arguments on to one that prints
// them, with the name of the last one.
func (c *context) printers() map[program.ID]string {
	type relay struct{ from, to program.ID }
	out := map[program.ID]string{}
	var relays []relay
	for _, pkg := range c.Sorted() {
		for _, r := range pkg.Relays {
			from := pkg.ID(r.From)
			switch {
			case r.Func != facts.None:
				relays = append(relays, relay{from, pkg.ID(r.Func)})
			case out[from] == "" && models.Match(c.models.Printing.Printers, r.Callee):
				out[from] = r.Callee
			}
		}
	}
	for found := true; found; {
		found = false
		for _, r := range relays {
			if out[r.from] == "" && out[r.to] != "" {
				out[r.from], found = out[r.to], true
			}
		}
	}
	return out
}
