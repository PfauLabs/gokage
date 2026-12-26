package rules

import (
	"fmt"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
)

// incompleteCopy reports functions that copy or compare a struct field by field and leave out a
// field that other code sets and reads.
func incompleteCopy(c *context) []*diag.Finding {
	var out []*diag.Finding
	// Two comparisons that leave out the same thing do so on purpose.
	custom := map[string]int{}
	for _, pkg := range c.Sorted() {
		for _, w := range pkg.Fieldwise {
			for _, k := range w.Missing {
				if field := c.Symbols[pkg.ID(k)]; w.Compares && field.Decl != nil {
					custom[field.Decl.Name]++
				}
			}
		}
	}
	for _, pkg := range c.Sorted() {
		for i := range pkg.Fieldwise {
			w := &pkg.Fieldwise[i]
			if pkg.TestSupport || !maintained(pkg, w.Pos.File) {
				continue
			}
			fn := pkg.ID(w.Func)
			var names []string
			evidence := []string{fmt.Sprintf("it names %d fields one by one", w.Named)}
			for _, k := range w.Missing {
				if field := c.Symbols[pkg.ID(k)]; field.Decl != nil && !(w.Compares && custom[field.Decl.Name] > 1) && c.forgotten(field, fn, w.Compares) {
					names = append(names, "`"+field.Decl.Name+"`")
					evidence = append(evidence, fmt.Sprintf("`%s` is set at %s and read at %s", field.Decl.Name, c.firstUse(field, fn, facts.Write), c.firstUse(field, fn, facts.Read)))
				}
			}
			if len(names) == 0 {
				continue
			}
			does, result := "copies", "copy"
			if w.Compares {
				does, result = "compares", "comparison"
			}
			missing, by := strings.Join(names, " and "), "`"+c.Display(fn)+"`"
			out = append(out, &diag.Finding{
				Key: c.Symbols[fn].Name, At: program.Place(pkg, w.Pos),
				Message:  fmt.Sprintf("%s %s all fields of `%s` but %s", by, does, c.Display(pkg.ID(w.Type)), missing),
				Evidence: evidence,
				Fix:      fmt.Sprintf("handle %s in %s", missing, by),
				LegitIf:  fmt.Sprintf("the %s must leave it out; then name the field in a comment in the function", result),
			})
		}
	}
	return numbered(out)
}

// forgotten tells whether production code sets the field and reads it, elsewhere than in fn, and
// whether nobody who calls fn takes care of the field.
func (c *context) forgotten(field *program.Symbol, fn program.ID, compares bool) bool {
	if compares && slices.Contains([]string{"id", "name", "createdat", "updatedat"}, strings.ToLower(field.Decl.Name)) {
		return false
	}
	called := map[program.ID]int32{} // the first line on which a function calls fn
	for _, i := range c.Symbols[fn].In {
		if r := &c.Refs[i]; called[r.From] == 0 || r.Line < called[r.From] {
			called[r.From] = r.Line
		}
	}
	written, read := false, false
	for _, i := range field.In {
		r := &c.Refs[i]
		if r.From == fn || r.Test {
			continue
		}
		switch r.Access {
		case facts.Write, facts.Address:
			if line := called[r.From]; line > 0 && r.Line >= line {
				return false
			}
			written = true
		case facts.Read, facts.Call, facts.Compared, facts.Tested:
			read = true
		case facts.InType, facts.Assertion:
		}
	}
	return written && read
}

func (c *context) firstUse(field *program.Symbol, fn program.ID, access facts.Access) string {
	for _, i := range field.In {
		if r := &c.Refs[i]; !r.Test && r.From != fn && (r.Access == access || access == facts.Read && r.Access != facts.Write && r.Access != facts.Address || access == facts.Write && r.Access == facts.Address) {
			return refPlace(r)
		}
	}
	return ""
}

// unfedMetric reports metrics that the code makes and registers and never updates.
func unfedMetric(c *context) []*diag.Finding {
	fed := map[program.ID]bool{}
	for _, pkg := range c.Sorted() {
		for _, k := range pkg.Fed {
			fed[pkg.ID(k)] = true
		}
	}
	var out []*diag.Finding
	for _, s := range c.Symbols {
		if s.Decl == nil || s.Decl.Kind != facts.Var && s.Decl.Kind != facts.Field || fed[s.ID] || !s.Handwritten() || s.Decl.Planned || s.Decl.Unused || s.Decl.Kept || c.IsPublic(s) || c.UsedUnseen(s) {
			continue
		}
		kind, ok := strings.CutPrefix(strings.TrimPrefix(s.Decl.Type, "*"), "github.com/prometheus/client_golang/prometheus.")
		if !ok || !slices.Contains([]string{"Counter", "Gauge", "Histogram", "Summary", "CounterVec", "GaugeVec", "HistogramVec", "SummaryVec"}, kind) {
			continue
		}
		registered := ""
		for _, i := range s.In {
			if r := &c.Refs[i]; !r.Test && r.Access != facts.Write {
				registered = refPlace(r)
			}
		}
		if registered == "" {
			continue // write-only-field or unwired-code knows
		}
		name := "`" + c.Display(s.ID) + "`"
		out = append(out, &diag.Finding{
			Key: s.Name, At: c.At(s.ID),
			Message:  fmt.Sprintf("the metric %s is registered, but nothing ever updates it", name),
			Evidence: []string{"registered at " + registered, "it stays at zero or is missing for good, and so does every graph and alert on it"},
			Fix:      fmt.Sprintf("update %s where the thing happens that it counts, or delete it", name),
			LegitIf:  "the code that updates it is about to come",
		})
	}
	return out
}
