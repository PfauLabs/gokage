package rules

import (
	"fmt"
	"slices"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
	"github.com/PfauLabs/gokage/models"
)

// errorFlow links what the packages know about errors, so that a check can follow an error
// from where somebody looks at it back to where it was made.
type errorFlow struct {
	*context
	graph    *program.Graph
	sites    map[*facts.Site]*program.Site
	results  map[program.ProcID][]*facts.ErrorResult
	args     map[*program.Site][]*facts.ErrorArg
	asks     map[program.ProcID][]*facts.ErrorAsk
	failures map[program.ProcID][]*facts.Failure
	// sentinels says what is in an error variable of the project, by its name.
	sentinels map[string]sentinel
}

type sentinel struct {
	pkg *program.Package
	*facts.Sentinel
}

func newErrorFlow(c *context) *errorFlow {
	e := &errorFlow{context: c, graph: c.graph(), sites: map[*facts.Site]*program.Site{},
		results: map[program.ProcID][]*facts.ErrorResult{}, args: map[*program.Site][]*facts.ErrorArg{},
		asks: map[program.ProcID][]*facts.ErrorAsk{}, failures: map[program.ProcID][]*facts.Failure{},
		sentinels: map[string]sentinel{}}
	base := map[*program.Package]program.ProcID{}
	for i, proc := range e.graph.Procs {
		if _, ok := base[proc.Pkg]; !ok {
			base[proc.Pkg] = program.ProcID(i)
		}
		for _, s := range proc.Sites {
			e.sites[s.Site] = s
		}
	}
	for _, pkg := range c.Sorted() {
		for i := range pkg.Errors.Results {
			r := &pkg.Errors.Results[i]
			id := base[pkg] + program.ProcID(r.Proc)
			e.results[id] = append(e.results[id], r)
		}
		for i := range pkg.Errors.Args {
			a := &pkg.Errors.Args[i]
			site := e.site(pkg, a.Site)
			e.args[site] = append(e.args[site], a)
		}
		for i := range pkg.Errors.Asks {
			a := &pkg.Errors.Asks[i]
			id := base[pkg] + program.ProcID(a.Proc)
			e.asks[id] = append(e.asks[id], a)
		}
		for i := range pkg.Errors.Failures {
			f := &pkg.Errors.Failures[i]
			id := base[pkg] + program.ProcID(f.Proc)
			e.failures[id] = append(e.failures[id], f)
		}
		for i := range pkg.Errors.Sentinels {
			s := &pkg.Errors.Sentinels[i]
			e.sentinels[pkg.Keys[s.Var]] = sentinel{pkg, s}
		}
	}
	return e
}

func (e *errorFlow) site(pkg *program.Package, i int32) *program.Site { return e.sites[&pkg.Sites[i]] }

// frame is a call that the trace went into, so that it leaves by the same one.
type frame struct {
	site  *program.Site
	outer *frame
	depth int
}

// sure tells whether each of the calls has only one function to go to.
func (f *frame) sure() bool {
	for ; f != nil; f = f.outer {
		if len(f.site.Calls) != 1 {
			return false
		}
	}
	return true
}

// deepestTrace bounds how many calls a trace goes into. Few errors come from further away.
const deepestTrace = 8

// step is an error on the way from where somebody looks at it to where it was made.
type step struct {
	facts.Origin
	// proc is the function that the origin is about; the initializer of a sentinel has none.
	proc program.ProcID
	pkg  *program.Package
	at   *frame
	// wrapped: another error holds this one, so that only errors.Is and errors.As find it.
	wrapped bool
	// lost is the last place on the way that keeps only the text of the error.
	lost *loss
	// sentinel is the variable of ours that holds the error.
	sentinel string
	// past is the last return on the way that some errors do not come through.
	past *selection
}

// selection is a return statement behind questions that some errors have answered with yes, with
// those that the error meets later.
type selection struct {
	*facts.ErrorResult
	outer *selection
}

// takenOut tells whether code on the way has returned something else for an error with the name.
func (e *errorFlow) takenOut(s step, name string) bool {
	for p := s.past; p != nil; p = p.outer {
		if slices.ContainsFunc(p.Not, func(not string) bool { return e.same(not) == name }) {
			return true
		}
	}
	return false
}

// loss is an erasure on the way, with those before it.
type loss struct {
	*facts.Erasure
	pkg  *program.Package
	proc program.ProcID
	// of is the error whose text is kept.
	of    facts.Origin
	outer *loss
}

// trace follows errors of a function back to their origins and calls visit for each step.
// It does not go into a step for which visit returns false.
func (e *errorFlow) trace(proc program.ProcID, from []facts.Origin, visit func(step) bool) {
	type key struct {
		facts.Origin
		proc     program.ProcID
		pkg      *program.Package
		site     *program.Site
		erased   *facts.Erasure
		sentinel string
		past     *facts.ErrorResult
		wrapped  bool
	}
	seen := map[key]bool{}
	var stack []step
	push := func(s step, from []facts.Origin) {
		for _, o := range slices.Backward(from) {
			next := s
			next.Origin = o
			next.wrapped = s.wrapped || o.Wrapped
			if o.Erased != 0 {
				next.lost = &loss{&s.pkg.Errors.Erasures[o.Erased-1], s.pkg, s.proc, o, s.lost}
			}
			k := key{Origin: o, proc: next.proc, pkg: next.pkg, sentinel: next.sentinel, wrapped: next.wrapped}
			if next.at != nil {
				k.site = next.at.site
			}
			if next.lost != nil {
				k.erased = next.lost.Erasure
			}
			if next.past != nil {
				k.past = next.past.ErrorResult
			}
			if !seen[k] {
				seen[k] = true
				stack = append(stack, next)
			}
		}
	}
	push(step{proc: proc, pkg: e.graph.Procs[proc].Pkg}, from)
	for len(stack) > 0 {
		s := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if !visit(s) {
			continue
		}
		switch s.Kind {
		case facts.Returned:
			e.into(s, push)
		case facts.Given:
			e.outOf(s, push)
		case facts.Variable:
			if v, ok := e.sentinels[s.Name]; ok {
				push(step{proc: -1, pkg: v.pkg, at: s.at, wrapped: s.wrapped, lost: s.lost, sentinel: s.Name, past: s.past}, v.From)
			}
		default: // made here, or unknown
		}
	}
}

// neverFails tells whether every error that the function returns is nil in the end.
func (e *errorFlow) neverFails(proc program.ProcID) bool {
	known := func(proc program.ProcID, index int32) bool {
		found := false
		for _, r := range e.results[proc] {
			if r.Index == index || index < 0 {
				if len(r.From) == 0 {
					return false
				}
				found = true
			}
		}
		return found
	}
	if !known(proc, -1) {
		return false
	}
	never := true
	for _, r := range e.results[proc] {
		e.trace(proc, r.From, func(s step) bool {
			if s.Kind == facts.NilError {
				return false
			}
			never = never && s.Kind == facts.Returned && (s.at == nil || s.at.depth < deepestTrace)
			if never {
				site := e.site(s.pkg, s.Index)
				never = site.Exact && len(site.Calls) == 1 && known(site.Calls[0], s.Result)
			}
			return never
		})
	}
	return never
}

// into follows an error into the functions that may have returned it.
func (e *errorFlow) into(s step, push func(step, []facts.Origin)) {
	site := e.site(s.pkg, s.Index)
	if slices.ContainsFunc(site.Foreign, func(name string) bool { return models.Match(e.models.Errors.Wrappers, name) }) {
		holder := s
		holder.wrapped = true
		for _, a := range e.args[site] {
			push(holder, a.From)
		}
	}
	in := &frame{site, s.at, 1}
	if s.at != nil {
		in.depth = s.at.depth + 1
	}
	if in.depth > deepestTrace {
		return
	}
	for _, to := range site.Calls {
		for _, r := range e.results[to] {
			if r.Index == s.Result {
				past := s.past
				if len(r.Not) > 0 {
					past = &selection{r, past}
				}
				push(step{proc: to, pkg: e.graph.Procs[to].Pkg, at: in, wrapped: s.wrapped, lost: s.lost, past: past}, r.From)
			}
		}
	}
}

// outOf follows a parameter to the arguments: of the call that the trace came in by, else of
// all calls.
func (e *errorFlow) outOf(s step, push func(step, []facts.Origin)) {
	if s.proc < 0 {
		return
	}
	sites, outer := e.graph.Procs[s.proc].In, (*frame)(nil)
	if s.at != nil {
		sites, outer = []*program.Site{s.at.site}, s.at.outer
	}
	for _, site := range sites {
		for _, a := range e.args[site] {
			if a.Index == s.Index {
				push(step{proc: site.Caller, pkg: e.graph.Procs[site.Caller].Pkg, at: outer, wrapped: s.wrapped, lost: s.lost, past: s.past}, a.From)
			}
		}
	}
}

// names lists the errors that a step stands for: a variable, a type, or what a library
// function is known to return.
func (e *errorFlow) names(s step) []string {
	switch s.Kind {
	default:
		return nil
	case facts.Variable, facts.Typed:
		return []string{e.same(s.Name)}
	case facts.Returned:
		var out []string
		for _, name := range e.site(s.pkg, s.Index).Foreign {
			for _, known := range e.models.Errors.Returns {
				if models.Match(known.Functions, name) {
					out = append(out, known.Errors...)
				}
			}
		}
		return out
	}
}

func (e *errorFlow) same(name string) string {
	if first, ok := e.models.Errors.Same[name]; ok {
		return first
	}
	return name
}

// source names what an error comes from: the called function, when there is one.
func (e *errorFlow) source(proc program.ProcID, from []facts.Origin) string {
	pkg := e.graph.Procs[proc].Pkg
	for _, o := range from {
		if o.Kind == facts.Returned {
			return e.calleeName(e.site(pkg, o.Index))
		}
	}
	return "the call"
}

func (e *errorFlow) calleeName(s *program.Site) string {
	switch {
	case len(s.Targets) == 1 && s.Targets[0].Method != 0:
		return "`" + e.Display(e.graph.Procs[s.Caller].Pkg.ID(s.Targets[0].Method-1)) + "`"
	case s.Exact && len(s.Calls) == 1:
		return e.ProcName(e.graph, s.Calls[0])
	case s.Exact && len(s.Foreign) == 1:
		return "`" + s.Foreign[0] + "`"
	}
	return "the call"
}

// maintained tells whether findings about a function make sense: production code that people
// write.
func (e *errorFlow) maintained(proc program.ProcID) bool {
	p := e.graph.Procs[proc]
	if p.Test || p.File < 0 || p.Pkg.Files[p.File].Generated || p.Pkg.Files[p.File].Copied {
		return false
	}
	return p.Symbol == program.None || e.Symbols[p.Symbol].Handwritten()
}

// logs tells whether a call logs the errors it gets.
func (e *errorFlow) logs(s *program.Site) bool {
	if slices.ContainsFunc(e.args[s], func(a *facts.ErrorArg) bool { return models.Match(e.models.Logging.Quiet, a.Begun) }) {
		return false
	}
	return slices.ContainsFunc(s.Foreign, func(name string) bool {
		return models.Match(e.models.Logging.Loggers, name) ||
			models.Match(e.models.Logging.Writers, name) && slices.ContainsFunc(e.args[s], func(a *facts.ErrorArg) bool { return a.Stderr })
	})
}

// logsAndExits does the same for calls that end the process.
func (e *errorFlow) logsAndExits(s *program.Site) bool {
	return slices.ContainsFunc(s.Foreign, func(name string) bool { return models.Match(e.models.Logging.Exits, name) })
}

// howLost words an Erasure: "`fmt.Errorf` with `%v`".
func howLost(at *facts.Erasure) string {
	if at.Verb == "" {
		return "`" + at.Call + "` with its text"
	}
	return "`" + at.Call + "` with `%" + at.Verb + "`"
}

func (e *errorFlow) sitePlace(s *program.Site) string {
	return fmt.Sprintf("%s:%d:%d", e.graph.Procs[s.Caller].Pkg.Files[s.File].Path, s.Line, s.Column)
}

func posPlace(pkg *program.Package, p facts.Pos) string {
	return fmt.Sprintf("%s:%d:%d", pkg.Files[p.File].Path, p.Line, p.Column)
}

// holder names the function that a finding is about, in the key and in the text.
func (e *errorFlow) holder(proc program.ProcID) (key, text string) {
	p := e.graph.Procs[proc]
	if p.Symbol == program.None {
		return p.Pkg.Path, e.ProcName(e.graph, proc)
	}
	return e.Symbols[p.Symbol].Name, e.ProcName(e.graph, proc)
}

// declared is where a suppression silences a finding about the function as a whole.
func (e *errorFlow) declared(proc program.ProcID) []diag.Location {
	if id := e.graph.Procs[proc].Symbol; id != program.None {
		return []diag.Location{e.At(id)}
	}
	return nil
}

// some keeps the first lines of a long list of evidence.
func some(lines []string, noun string) []string {
	const most = 5
	if len(lines) <= most {
		return lines
	}
	return append(slices.Clone(lines[:most]), "and "+diag.Counted(len(lines)-most, noun)+" more")
}

// numbered makes the keys of similar findings in one function unique.
func numbered(findings []*diag.Finding) []*diag.Finding {
	seen := map[string]int{}
	for _, f := range findings {
		seen[f.Key]++
		if n := seen[f.Key]; n > 1 {
			f.Key = fmt.Sprintf("%s #%d", f.Key, n)
		}
	}
	return findings
}

// quotedErrors shortens and quotes names of errors, sorted.
func (e *errorFlow) quotedErrors(names []string) []string {
	out := make([]string, len(names))
	for i, name := range names {
		out[i] = "`" + e.Short(name) + "`"
	}
	slices.Sort(out)
	return slices.Compact(out)
}
