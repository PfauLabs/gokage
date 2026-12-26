package rules

import (
	"fmt"
	"slices"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
)

// locked says how a mutex is held.
type locked uint8

const (
	free locked = iota
	reading
	writing
)

// fieldUses are the uses of one field whose struct has a mutex.
type guardedUse struct {
	*facts.Guarded
	pkg  *program.Package
	held locked
}

// unguardedField reports fields that nearly all code uses under the mutex of their struct, where
// some code uses them without it, and writes under a lock for reading.
func unguardedField(c *context) []*diag.Finding {
	entry := c.heldOnEntry()
	uses := map[program.ID][]guardedUse{}
	for _, pkg := range c.Sorted() {
		if pkg.TestSupport {
			continue
		}
		for i := range pkg.Guarded {
			g := &pkg.Guarded[i]
			if g.Fresh || !maintained(pkg, g.Pos.File) {
				continue
			}
			u := guardedUse{g, pkg, locked(g.Held)}
			if g.Assumed && !g.Spawned {
				u.held = writing
			}
			if g.OnReceiver && !g.Spawned {
				u.held = max(u.held, entry[pkg.ID(g.From)])
			}
			if u.held == free && g.Other {
				continue // the mutex of something around it may guard this one too
			}
			id := pkg.ID(g.Field)
			uses[id] = append(uses[id], u)
		}
	}
	var out []*diag.Finding
	for _, s := range c.Symbols {
		all := uses[s.ID]
		if all == nil || !s.Handwritten() {
			continue
		}
		if f := c.unguarded(s, all); f != nil {
			out = append(out, f)
		}
	}
	return out
}

// heldOnEntry finds the methods that are only ever called while the mutex of their receiver is
// held, or on a value that nobody else has yet.
func (c *context) heldOnEntry() map[program.ID]locked {
	type site struct {
		from program.ID
		*facts.LockCall
	}
	sites := map[program.ID][]site{}
	for _, pkg := range c.Sorted() {
		for i := range pkg.LockCalls {
			l := &pkg.LockCalls[i]
			sites[pkg.ID(l.Func)] = append(sites[pkg.ID(l.Func)], site{pkg.ID(l.From), l})
		}
	}
	entry := map[program.ID]locked{}
	for id, calls := range sites {
		known := 0
		for _, i := range c.Symbols[id].In {
			if r := &c.Refs[i]; !r.Test && r.Access != facts.Assertion {
				known++
			}
		}
		if known == len(calls) { // else somebody has it as a value
			entry[id] = writing
		}
	}
	for changed := true; changed; {
		changed = false
		for id, now := range entry {
			least := now
			for _, s := range sites[id] {
				held := locked(s.Held)
				if s.Fresh || s.Assumed {
					held = writing
				}
				if s.OnReceiver {
					held = max(held, entry[s.from])
				}
				least = min(least, held)
			}
			if least < now {
				entry[id], changed = least, true
			}
		}
	}
	return entry
}

func (c *context) unguarded(s *program.Symbol, all []guardedUse) *diag.Finding {
	var guarded, bare, shared []guardedUse
	written := false
	for _, u := range all {
		if u.Address {
			return nil
		}
		switch {
		case u.held == free:
			bare = append(bare, u)
		case u.Write && u.held == reading:
			shared = append(shared, u)
		default:
			guarded = append(guarded, u)
			written = written || u.Write
		}
	}
	place := func(u guardedUse) string { return posPlace(u.pkg, u.Pos) }
	name := "`" + c.Display(s.ID) + "`"
	if len(shared) > 0 && !shared[0].Explained {
		u := shared[0]
		return &diag.Finding{
			Key: s.Name + " shared", At: program.Place(u.pkg, u.Pos),
			Message:  fmt.Sprintf("%s changes %s while it holds the mutex only for reading", c.funcName(u), name),
			Evidence: []string{"others may read or change it at the same time under `RLock`"},
			Fix:      "take the mutex with `Lock`",
			LegitIf:  "only one goroutine can get here",
		}
	}
	if !written || len(guarded) < 3 || len(guarded) < 3*len(bare) || len(bare) == 0 {
		return nil
	}
	bare = slices.DeleteFunc(bare, func(u guardedUse) bool { return u.Explained })
	if len(bare) == 0 {
		return nil
	}
	i := max(0, slices.IndexFunc(bare, func(u guardedUse) bool { return u.Write }))
	u := bare[i]
	verb := "reads"
	if u.Write {
		verb = "changes"
	}
	f := &diag.Finding{
		Key: s.Name, At: program.Place(u.pkg, u.Pos),
		Message:  fmt.Sprintf("%s %s %s without the mutex that guards it elsewhere", c.funcName(u), verb, name),
		Evidence: []string{fmt.Sprintf("%s of it hold the mutex, such as at %s", diag.Counted(len(guarded), "other use"), place(guarded[0]))},
		Fix:      fmt.Sprintf("in %s, hold the mutex around the use", c.funcName(u)),
		LegitIf:  "only one goroutine has the value at this point; then say so in a comment",
	}
	if len(bare) > 1 {
		var others []string
		for j, o := range bare {
			if j != i {
				others = append(others, place(o))
			}
		}
		f.Evidence = append(f.Evidence, "also without it at "+firstPlaces(others))
	}
	return f
}

func (c *context) funcName(u guardedUse) string {
	if id := u.pkg.ID(u.From); id != program.None {
		return "`" + c.Display(id) + "`"
	}
	return u.pkg.Files[u.Pos.File].Path
}
