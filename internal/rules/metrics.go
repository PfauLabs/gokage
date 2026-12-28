package rules

import (
	"fmt"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
)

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
		if s.Decl == nil || s.Decl.Kind != facts.Var && s.Decl.Kind != facts.Field || fed[s.ID] || c.leftAlone(s) {
			continue
		}
		kind, ok := strings.CutPrefix(strings.TrimPrefix(s.Decl.Type, "*"), facts.Prometheus+".")
		if !ok || !slices.Contains(facts.Metrics, kind) {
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
