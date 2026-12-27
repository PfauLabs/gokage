package rules

import (
	"fmt"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
	"github.com/PfauLabs/gokage/models"
)

// unsetField reports fields that production code reads and that nothing ever sets, tests
// included. They hold zero for good, and so what the code does with them is not what it says.
func unsetField(c *context) []*diag.Finding {
	filled := c.filledFromOutside()
	var out []*diag.Finding
	last := program.None // the struct of the last finding, if nothing sets any of its fields
	for _, s := range c.Symbols {
		if s.Decl == nil || s.Decl.Kind != facts.Field || !s.Handwritten() || s.Parent == program.None || s.Decl.Embedded ||
			s.Decl.Tag != "" || s.File.Constrained || c.IsPublic(s) || c.UsedUnseen(s) || c.Symbols[s.Parent].Decl.Kind == facts.Field || !startsEmpty(s.Decl.Type) {
			continue
		}
		owner := c.structOf(s)
		if o := c.Symbols[owner]; !c.live()[owner] || filled[owner] || o.Decl.Generic || o.Decl.Unused || o.Decl.Partial || c.injected(o) {
			continue
		}
		if reads := c.readsOfUnset(s); len(reads) > 0 {
			if owner == last {
				f := out[len(out)-1]
				f.Evidence[1] = "nothing sets any field of `" + c.Display(owner) + "`, tests included"
				continue
			}
			out = append(out, c.neverSet(s, reads))
			if last = owner; c.anySet(owner) {
				last = program.None
			}
		}
	}
	return out
}

// anySet tells whether some code sets a field of the struct.
func (c *context) anySet(owner program.ID) bool {
	return slices.ContainsFunc(c.Symbols[owner].Children, func(id program.ID) bool {
		return slices.ContainsFunc(c.Symbols[id].In, func(i int32) bool {
			a := c.Refs[i].Access
			return a == facts.Write || a == facts.Address
		})
	})
}

// injected tells whether a library fills the struct, as fx does with one that embeds fx.In: it has
// a type of others inside, or a tag at some field.
func (c *context) injected(owner *program.Symbol) bool {
	return slices.ContainsFunc(owner.Children, func(id program.ID) bool {
		d := c.Symbols[id].Decl
		return d.Kind == facts.Field && (d.Tag != "" || d.Embedded && len(d.Exposes) == 0 && strings.Contains(d.Type, "."))
	})
}

// startsEmpty: the zero value of the type is a value of its own that methods cannot change. A
// struct or an array has parts that the code may set one by one.
func startsEmpty(typ string) bool {
	if strings.HasPrefix(typ, "*") || strings.HasPrefix(typ, "[]") || strings.HasPrefix(typ, "map[") || strings.HasPrefix(typ, "func(") || strings.HasPrefix(typ, "chan ") {
		return true
	}
	switch typ {
	case "string", "bool", "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64", "float32", "float64", "error", "time.Duration":
		return true
	}
	return false
}

// filledFromOutside finds the types whose values get into code that may set fields without naming
// them: a decoder, or whoever takes an any with a pointer to them.
func (c *context) filledFromOutside() map[program.ID]bool {
	out := c.spread(func(_ *program.Package, v facts.Conversion) bool {
		return v.TypeArg && !models.Match(c.models.Values.Carriers, v.Into) || v.Empty && v.Behind && !c.carried(v) && !models.Match(c.models.Printing.Printers, v.Into)
	}, false)
	for _, pkg := range c.Sorted() {
		for _, k := range pkg.Compared { // a conversion from other memory or from another struct is among these
			out[pkg.ID(k)] = true
		}
	}
	return out
}

// readsOfUnset lists the places where production code reads the field, nil if anything may set it.
func (c *context) readsOfUnset(s *program.Symbol) (places []string) {
	copied, answered := true, true
	for _, i := range s.In {
		switch r := &c.Refs[i]; r.Access {
		case facts.Assertion:
		case facts.Read, facts.Call, facts.Compared, facts.Ordered, facts.Listed, facts.Tested:
			if !r.Test {
				places = append(places, refPlace(r))
				copied = copied && r.For != facts.None && c.setOtherwise(r.Pkg.ID(r.For), s)
				answered = answered && r.From != program.None && c.givesOnly(r.From)
			}
		default:
			return nil
		}
	}
	// A field that is only copied into its twin, or given out by a method, shows nothing wrong here.
	if copied || answered {
		return nil
	}
	return places
}

// setOtherwise tells whether a field gets values from other places than the one that s is copied in,
// or whether it goes to a file or to a database.
func (c *context) setOtherwise(id program.ID, s *program.Symbol) bool {
	to := c.Symbols[id]
	if to.Decl == nil || to.Decl.Tag != "" {
		return true
	}
	writes := 0
	for _, i := range to.In {
		if c.Refs[i].Access == facts.Write && !c.Refs[i].Test {
			writes++
		}
	}
	return writes > len(s.In)
}

// givesOnly: a method such as `func (e *Error) Unwrap() error { return e.err }`.
func (c *context) givesOnly(id program.ID) bool {
	s := c.Symbols[id]
	return s.Decl.Kind == facts.Method && s.Body != nil && s.Body.OneLine && s.Body.Size <= 4
}

func (c *context) neverSet(s *program.Symbol, reads []string) *diag.Finding {
	name := "`" + c.Display(s.ID) + "`"
	return &diag.Finding{
		Key: s.Name, At: c.At(s.ID),
		Message:  fmt.Sprintf("field %s is read, but nothing ever sets it", name),
		Evidence: []string{"read at " + firstPlaces(reads), "no code gives it a value, tests included, so it is always the zero value"},
		Fix:      fmt.Sprintf("set %s where the struct is made; or delete it with the code that depends on it", name),
		LegitIf:  fmt.Sprintf("something sets %s by reflection, or the code that sets it is about to come", name),
	}
}
