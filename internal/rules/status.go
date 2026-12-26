package rules

import (
	"fmt"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
)

// uncheckedStatus reports HTTP responses whose body the code saves or decodes while nobody looks at
// the status: a page that says 404 becomes the file, or an answer without any value.
func uncheckedStatus(c *context) []*diag.Finding {
	asks := map[program.ID]bool{}
	transport := false // a RoundTrip of the project may turn a bad status into an error
	for _, pkg := range c.Sorted() {
		for _, k := range pkg.AsksStatus {
			id := pkg.ID(k)
			asks[id] = true
			transport = transport || id != program.None && c.Symbols[id].Decl.Name == "RoundTrip" && !pkg.TestSupport && !c.Symbols[id].File.Test
		}
	}
	var out []*diag.Finding
	for _, pkg := range c.Sorted() {
		for i := range pkg.Responses {
			r := &pkg.Responses[i]
			if r.Explained || !maintained(pkg, r.Pos.File) || pkg.Files[r.Pos.File].Test || pkg.Files[r.Pos.File].Generated {
				continue
			}
			callee := r.Callee
			if r.Func != facts.None {
				id := pkg.ID(r.Func)
				if c.Symbols[id].Decl == nil || c.Symbols[id].Decl.Kind != facts.Func && c.Symbols[id].Decl.Kind != facts.Method || c.looksAtStatus(id, asks, 4) {
					continue
				}
				callee = c.Display(id)
			} else if !strings.HasPrefix(callee, "net/http.") && !strings.HasPrefix(callee, "(*net/http.Client).") || transport && strings.HasPrefix(callee, "(") {
				continue
			}
			where := "`" + strings.TrimSuffix(c.holderName(pkg, r.From), ".init") + "`"
			f := &diag.Finding{
				Key: holder(pkg, r.From) + " " + r.Callee, At: program.Place(pkg, r.Use),
				Message:  fmt.Sprintf("%s returns what it decodes from an HTTP answer without a look at the status", where),
				Evidence: []string{fmt.Sprintf("`%s` gives the answer at %s:%d, and it is no error for it when the server says 404 or 500", callee, pkg.Files[r.Pos.File].Path, r.Pos.Line), "the page that explains the failure decodes to an empty value, and nothing here tells the two apart"},
				Fix:      fmt.Sprintf("in %s, return an error if `StatusCode` is not the expected one, before the body is used", where),
				LegitIf:  "the server answers every request with 200",
			}
			if r.Saved {
				f.Message = fmt.Sprintf("%s saves the body of an HTTP answer without a look at the status", where)
				f.Evidence[1] = fmt.Sprintf("`%s` then writes the page that explains the failure into the file", r.Code)
			}
			out = append(out, f)
		}
	}
	return numbered(out)
}

// looksAtStatus tells whether a function of the project, or one that it calls, may ask for the status.
func (c *context) looksAtStatus(id program.ID, asks map[program.ID]bool, depth int) bool {
	if asks[id] || depth == 0 || slices.ContainsFunc(c.foreignCalls()[id], func(name string) bool {
		host, _, _ := strings.Cut(foreignPackage(name), "/")
		return strings.Contains(host, ".") // a client of others may know what 404 means
	}) {
		return true
	}
	for _, i := range c.Symbols[id].Out {
		if r := &c.Refs[i]; r.Access == facts.Call && r.To != id && c.Symbols[r.To].Decl != nil {
			if c.Symbols[r.To].Decl.Kind == facts.InterfaceMethod || c.looksAtStatus(r.To, asks, depth-1) {
				return true
			}
		}
	}
	return false
}

func (c *context) holderName(pkg *program.Package, from facts.Key) string {
	if from == facts.None {
		return pkg.Path + ".init"
	}
	return c.Display(pkg.ID(from))
}
