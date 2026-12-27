package rules

import (
	"fmt"
	"strings"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
)

// neverRegistered reports metrics and commands that the code makes and uses, but never adds to what
// would show or run them.
func neverRegistered(c *context) []*diag.Finding {
	type uses struct {
		made, elsewhere, tested bool
		used                    string
	}
	all := map[program.ID]*uses{}
	for _, pkg := range c.Sorted() {
		for _, r := range pkg.Registered {
			id := pkg.ID(r.Var)
			if all[id] == nil {
				all[id] = &uses{}
			}
			u, test := all[id], pkg.IsTest(r.Pos.File)
			switch {
			case r.How == facts.Elsewhere && test:
				u.tested = true
			case r.How == facts.Elsewhere:
				u.elsewhere = true
			case r.How == facts.Made:
				u.made = true
			case u.used == "" && !test:
				u.used = posPlace(pkg, r.Pos)
			}
		}
	}
	var out []*diag.Finding
	for _, s := range c.Symbols {
		u := all[s.ID]
		// Without a use, unwired-code and write-only-field know. An embedded one goes with its struct.
		if u == nil || !u.made || u.elsewhere || u.used == "" || c.leftAlone(s) || s.Decl.Embedded ||
			s.Decl.Kind == facts.Field && c.whole().encoded[c.structOf(s)] { // code may go through the fields by reflection

			continue
		}
		name := "`" + c.Display(s.ID) + "`"
		f := &diag.Finding{
			Key: s.Name, At: c.At(s.ID),
			Message:  fmt.Sprintf("the code updates the metric %s, but nothing ever registers it", name),
			Evidence: []string{"updated at " + u.used, "nobody who asks the program for its metrics gets this one"},
			Fix:      fmt.Sprintf("register %s, or delete it with the code that updates it", name),
			LegitIf:  "the code that registers it is about to come",
		}
		if strings.HasSuffix(s.Decl.Type, facts.Cobra+".Command") {
			f.Message = fmt.Sprintf("the code sets up the command %s, but nothing adds it to another one or runs it", name)
			f.Evidence = []string{"set up at " + u.used, "nobody can call it"}
			f.Fix = fmt.Sprintf("add %s with AddCommand, or delete it", name)
			f.LegitIf = "the command is about to come"
		}
		if u.tested {
			f.Evidence = append(f.Evidence, "only tests do")
		}
		out = append(out, f)
	}
	return out
}
