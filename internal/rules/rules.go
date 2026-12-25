// Package rules holds the checks. A check reads the program graph and reports findings; it
// never sees source text or types.
package rules

import (
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/program"
	"github.com/PfauLabs/gokage/internal/rule"
	"github.com/PfauLabs/gokage/models"
)

// context is what every check gets.
type context struct {
	*program.Program
	models *models.Models
	graph  func() *program.Graph
	errors func() *errorFlow
	// duplicates are the groups of functions that duplicate-body reports.
	duplicates func() [][]program.ID
	// live marks what production code uses, asked the methods whose shape an interface fixes.
	live, asked func() []bool
	calls       func() map[program.ID][]call
	siblings    func() map[sibling]int
	passedOn    func() map[param][]param
	// foreignCalls lists the functions outside the project that each function calls.
	foreignCalls func() map[program.ID][]string
	whole        func() wholeReads
}

// checks maps each rule to its code. A test makes sure that none is missing.
var checks = map[*rule.Rule]func(*context) []*diag.Finding{
	rule.UnwiredCode:            unwiredCode,
	rule.DuplicateBody:          duplicateBody,
	rule.SilentError:            silentError,
	rule.ErrorSourceErasure:     errorSourceErasure,
	rule.StringlyMatchedError:   stringlyMatchedError,
	rule.LogAndReturn:           logAndReturn,
	rule.SingleImplInterface:    singleImplInterface,
	rule.InertConfigField:       inertConfigField,
	rule.UnusedInterfaceMethod:  unusedInterfaceMethod,
	rule.WriteOnlyField:         writeOnlyField,
	rule.UnproducedVariant:      unproducedVariant,
	rule.InvariantArgument:      invariantArgument,
	rule.ForwardingWrapper:      forwardingWrapper,
	rule.RepeatedLogic:          repeatedLogic,
	rule.SwappedArguments:       swappedArguments,
	rule.StdlibReimplementation: stdlibReimplementation,
	rule.UntypedJSON:            untypedJSON,
	rule.AssertlessTest:         assertlessTest,
	rule.MockOnlyTest:           mockOnlyTest,
}

// Run applies the rules to the program.
func Run(p *program.Program, m *models.Models, selected []*rule.Rule) []*diag.Finding {
	ctx := &context{Program: p, models: m, graph: sync.OnceValue(p.Graph)}
	ctx.errors = sync.OnceValue(func() *errorFlow { return newErrorFlow(ctx) })
	ctx.live = sync.OnceValue(func() []bool { return ctx.reachable() })
	ctx.asked = sync.OnceValue(ctx.askedMethods)
	ctx.calls = sync.OnceValue(ctx.directCalls)
	ctx.siblings = sync.OnceValue(ctx.countSiblings)
	ctx.foreignCalls = sync.OnceValue(ctx.callsOutside)
	ctx.whole = sync.OnceValue(ctx.findWholeReads)
	ctx.passedOn = sync.OnceValue(ctx.forwarded)
	ctx.duplicates = sync.OnceValue(ctx.findDuplicates)
	var out []*diag.Finding
	for _, r := range selected {
		for _, f := range checks[r](ctx) {
			f.Rule = r
			out = append(out, f)
		}
	}
	return out
}

const shownNames = 7

// listed joins names for a sentence and counts those that do not fit.
func listed(names []string) string {
	more := ""
	if len(names) > shownNames {
		more = fmt.Sprintf(" and %d more", len(names)-shownNames)
		names = names[:shownNames]
	}
	return strings.Join(names, ", ") + more
}

func (c *context) quoted(ids []program.ID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = "`" + c.Display(id) + "`"
	}
	slices.Sort(out)
	return out
}

// refPlace is a use as "file:line:column".
func refPlace(r *program.Ref) string {
	return fmt.Sprintf("%s:%d:%d", r.Pkg.Files[r.File].Path, r.Line, r.Column)
}

// firstPlaces joins places and counts those that do not fit.
func firstPlaces(places []string) string {
	const shown = 3
	if len(places) <= shown {
		return strings.Join(places, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(places[:shown], ", "), len(places)-shown)
}

// declPlace is where a symbol is declared, as "file:line:column".
func (c *context) declPlace(id program.ID) string {
	at := c.At(id)
	return fmt.Sprintf("%s:%d:%d", at.File, at.Line, at.Column)
}
