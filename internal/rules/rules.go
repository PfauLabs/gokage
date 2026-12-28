// Package rules holds the checks. A check reads the program graph and reports findings; it
// never sees source text or types.
package rules

import (
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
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
	// inProduction and withTests know what code can reach, before it has started to look.
	inProduction, withTests func() *liveness
	calls                   func() map[program.ID][]call
	siblings                func() map[sibling]int
	passedOn                func() map[param][]param
	// foreignCalls lists the functions outside the project that each function calls.
	foreignCalls func() map[program.ID][]string
	whole        func() wholeReads
	mockOnly     func() map[program.ID]testReach
	// lost holds the findings of the two rules about lost errors.
	lost func() map[*rule.Rule][]*diag.Finding
}

// checks maps each rule to its code. A test makes sure that none is missing.
var checks = map[*rule.Rule]func(*context) []*diag.Finding{
	rule.UnwiredCode:            unwiredCode,
	rule.DuplicateBody:          duplicateBody,
	rule.SilentError:            silentError,
	rule.FalseSuccess:           falseSuccess,
	rule.NeverMatchingError:     neverMatchingError,
	rule.StringlyMatchedError:   stringlyMatchedError,
	rule.LogAndReturn:           logAndReturn,
	rule.InertConfigField:       inertConfigField,
	rule.PhantomSetting:         phantomSetting,
	rule.PhantomCommand:         phantomCommand,
	rule.PhantomExample:         phantomExample,
	rule.PhantomReference:       phantomReference,
	rule.UnusedInterfaceMethod:  unusedInterfaceMethod,
	rule.WriteOnlyField:         writeOnlyField,
	rule.UnsetField:             unsetField,
	rule.UnproducedVariant:      unproducedVariant,
	rule.InvariantArgument:      invariantArgument,
	rule.ForwardingWrapper:      forwardingWrapper,
	rule.RepeatedLogic:          repeatedLogic,
	rule.ForgottenRename:        forgottenRename,
	rule.StdlibReimplementation: stdlibReimplementation,
	rule.PrintedPointer:         printedPointer,
	rule.AnswersTwice:           answersTwice,
	rule.UnfedMetric:            unfedMetric,
	rule.NeverRegistered:        neverRegistered,
	rule.OneSidedContextKey:     oneSidedContextKey,
	rule.DeadChannel:            deadChannel,
	rule.UncheckedStatus:        uncheckedStatus,
	rule.UntypedJSON:            untypedJSON,
	rule.AssertlessTest:         assertlessTest,
	rule.MockOnlyTest:           mockOnlyTest,
}

// Run applies the rules to the program. If gokage has guessed what is public, spared gives the
// names that unwired-code would report as well if nothing were, by module.
func Run(p *program.Program, m *models.Models, selected []*rule.Rule) (all []*diag.Finding, spared map[string][]string) {
	ctx := &context{Program: p, models: m, graph: sync.OnceValue(p.Graph)}
	ctx.lost = sync.OnceValue(func() map[*rule.Rule][]*diag.Finding { return lostErrors(ctx) })
	ctx.errors = sync.OnceValue(func() *errorFlow { return newErrorFlow(ctx) })
	ctx.inProduction = sync.OnceValue(func() *liveness { return ctx.newLiveness(false) })
	ctx.withTests = sync.OnceValue(func() *liveness { return ctx.newLiveness(true) })
	ctx.live = sync.OnceValue(ctx.reachable)
	ctx.asked = sync.OnceValue(ctx.askedMethods)
	ctx.calls = sync.OnceValue(ctx.directCalls)
	ctx.siblings = sync.OnceValue(ctx.countSiblings)
	ctx.foreignCalls = sync.OnceValue(ctx.callsOutside)
	ctx.whole = sync.OnceValue(ctx.findWholeReads)
	ctx.mockOnly = sync.OnceValue(ctx.findMockOnly)
	ctx.passedOn = sync.OnceValue(ctx.forwarded)
	ctx.duplicates = sync.OnceValue(ctx.findDuplicates)
	// The checks only read the program, and share what they compute through the context.
	found := make([][]*diag.Finding, len(selected))
	var wg sync.WaitGroup
	for i, r := range selected {
		wg.Go(func() {
			found[i] = checks[r](ctx)
			for _, f := range found[i] {
				f.Rule = r
			}
		})
	}
	var dead []cluster
	unwired := slices.Index(selected, rule.UnwiredCode)
	if unwired >= 0 && p.Guessed {
		wg.Go(func() { dead = ctx.withoutPublic().deadCode() })
	}
	wg.Wait()
	if dead != nil {
		spared = ctx.spared(found[unwired], dead)
	}
	return slices.Concat(found...), spared
}

// listed joins names for a sentence.
func listed(names []string) string { return firstOf(names, 7) }

// firstPlaces joins places, which are longer.
func firstPlaces(places []string) string { return firstOf(places, 3) }

// firstOf joins up to so many items and counts those that do not fit.
func firstOf(items []string, most int) string {
	more := ""
	if len(items) > most {
		more = fmt.Sprintf(" and %d more", len(items)-most)
		items = items[:most]
	}
	return strings.Join(items, ", ") + more
}

// leftAlone tells whether a rule about what the code does with a field or variable has nothing to say:
// somebody plans, keeps or excuses the symbol, or it has uses that gokage does not see.
func (c *context) leftAlone(s *program.Symbol) bool {
	return !s.Handwritten() || s.Decl.Planned || s.Decl.Unused || s.Decl.Kept || c.IsPublic(s) || c.UsedUnseen(s)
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

// declPlace is where a symbol is declared, as "file:line:column".
func (c *context) declPlace(id program.ID) string {
	s := c.Symbols[id]
	return posPlace(s.Pkg, s.Decl.Pos)
}

// maintained tells whether a file is production code of the project, for facts that belong to
// no symbol.
func maintained(pkg *program.Package, file int32) bool {
	return !pkg.TestSupport && !pkg.Files[file].Copied
}

// holder names the function that some code is in.
func holder(pkg *program.Package, from facts.Key) string {
	if from == facts.None {
		return pkg.Path + ".init"
	}
	return pkg.Keys[from]
}
