package rules

import (
	"fmt"
	"go/token"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
	"github.com/PfauLabs/gokage/models"
)

// writeOnlyField reports fields that production code sets and that nothing reads, tests
// included. Settings that a decoder fills belong to inert-config-field.
func writeOnlyField(c *context) []*diag.Finding {
	var found []*program.Symbol
	written := map[program.ID]bool{}
	for _, s := range c.Symbols {
		if s.Decl == nil || s.Decl.Kind != facts.Field || !s.Handwritten() || s.Parent == program.None ||
			s.Decl.Embedded || c.Symbols[c.structOf(s)].Decl.Unused || s.Decl.Tag != "" || hasOwnFields(c, s) ||
			strings.HasSuffix(strings.ToLower(s.Decl.Type), "nocopy") {
			continue
		}
		owner := c.structOf(s)
		if !c.live()[owner] || isMock(c.Symbols[owner].Decl.Name) || c.mayBeRead(s) {
			continue
		}
		if writes, read := c.fieldWrites(s); !read && !s.Decl.Unused && (len(writes) > 0 || !c.named(s)) {
			found = append(found, s)
			written[s.ID] = true
		}
	}
	holders := c.holders()
	var out []*diag.Finding
	for _, s := range found {
		if !onlyIn(holders[c.structOf(s)], written) {
			writes, _ := c.fieldWrites(s)
			out = append(out, c.writtenField(s, writes))
		}
	}
	return out
}

// wholeReads holds the types of which some code may read fields without naming them, see
// findWholeReads.
type wholeReads struct{ compared, encoded map[program.ID]bool }

// mayBeRead tells whether a field can have readers that the references do not show.
func (c *context) mayBeRead(s *program.Symbol) bool {
	if s.Decl == nil || s.File.Constrained || c.IsPublic(s) || c.UsedUnseen(s) || c.repeatedStruct(s) {
		return true
	}
	owner, whole := c.structOf(s), c.whole()
	return whole.compared[owner] || whole.encoded[owner] && token.IsExported(s.Decl.Name)
}

// repeatedStruct tells whether the field is in a struct without a name that the package writes
// down again: values go from one to the other, and with them the reads.
func (c *context) repeatedStruct(s *program.Symbol) bool {
	holder := c.Symbols[s.Parent].Decl
	if holder.Kind != facts.Field {
		return false
	}
	_, inside, _ := strings.Cut(holder.Type, "struct{")
	inside = "struct{" + inside[:strings.LastIndexByte(inside, '}')+1]
	return slices.ContainsFunc(s.Pkg.Decls, func(d facts.Decl) bool {
		return d.Key != holder.Key && d.Kind != facts.TypeName && strings.Contains(d.Type, inside)
	})
}

// fieldWrites lists the places where production code sets the field, and tells whether any
// code reads it.
func (c *context) fieldWrites(s *program.Symbol) (places []string, read bool) {
	for _, i := range s.In {
		switch r := &c.Refs[i]; {
		case r.Access == facts.Assertion:
		case r.Access != facts.Write || r.Element:
			return nil, true // what is put into a map may be read through another name for the map
		case !r.Test:
			places = append(places, refPlace(r))
		}
	}
	return places, false
}

func (c *context) writtenField(s *program.Symbol, writes []string) *diag.Finding {
	name := "`" + c.Display(s.ID) + "`"
	f := &diag.Finding{
		Key: s.Name, At: c.At(s.ID),
		Message:  fmt.Sprintf("field %s is set but never read", name),
		Evidence: []string{"no code reads it, tests included"},
		Fix:      fmt.Sprintf("delete %s with the code that only computes its value; or read it where the value matters", name),
		LegitIf:  fmt.Sprintf("something reads %s by reflection, or it keeps a value alive", name),
	}
	if len(writes) == 0 {
		f.Message = fmt.Sprintf("field %s is never used", name)
		f.Evidence = []string{"no code sets or reads it, tests included"}
		f.Fix = fmt.Sprintf("delete %s; or set and read it where it was meant to matter", name)
		f.LegitIf = fmt.Sprintf("%s has to be there for the size or layout of the struct, or something uses it by reflection", name)
		return f
	}
	f.Evidence = append([]string{"set at " + firstPlaces(writes)}, f.Evidence...)
	return f
}

// settingTag finds fields that somebody fills from a configuration, whatever the library.
var settingTag = regexp.MustCompile(`\b(yaml|toml|env|envconfig|mapstructure|koanf|hcl|ini):"[^-"]`)

// manyMissing: a type without so many of its values is a list of what may come from outside.
const manyMissing = 3

// unproducedVariant reports constants that code checks for and that no code ever uses as a
// value, though it does so with others of their type.
func unproducedVariant(c *context) []*diag.Finding {
	made := c.filledTypes()
	for _, pkg := range c.Sorted() {
		for _, k := range pkg.Made {
			made[pkg.ID(k)] = true
		}
	}
	variants := map[string][]*program.Symbol{} // by type
	for _, s := range c.Symbols {
		if s.Decl != nil && s.Decl.Kind == facts.Field && settingTag.MatchString(s.Decl.Tag) {
			if typ, ok := c.ByName[strings.TrimLeft(s.Decl.Type, "[]*")]; ok {
				made[typ] = true
			}
		}
		if s.Decl != nil && s.Decl.Kind == facts.Const {
			variants[s.Decl.Type] = append(variants[s.Decl.Type], s)
		}
	}
	var out []*diag.Finding
	for _, name := range slices.Sorted(maps.Keys(variants)) {
		typ, ok := c.ByName[name]
		if !ok || made[typ] {
			continue
		}
		var produced []program.ID
		isProduced := map[program.ID]bool{} // by the first name of the constant
		checked := map[*program.Symbol][]string{}
		for _, s := range variants[name] {
			checks, used, inProduction := c.constantUses(s)
			if inProduction {
				produced = append(produced, s.ID)
			}
			switch {
			case used:
				isProduced[c.firstName(s)] = true
			case len(checks) > 0 && c.canGo(s):
				checked[s] = checks
			}
		}
		if len(produced) == 0 {
			continue // all values come from somewhere else, even if tests make some
		}
		maps.DeleteFunc(checked, func(s *program.Symbol, _ []string) bool { return isProduced[c.firstName(s)] })
		if len(checked) >= manyMissing {
			continue // a list of all there is outside, such as the kinds of files or of tokens
		}
		for _, s := range variants[name] {
			if checks := checked[s]; checks != nil {
				out = append(out, c.unproduced(s, checks, produced))
			}
		}
	}
	return out
}

// firstName follows `const A = other.A` to the constant that has the value itself.
func (c *context) firstName(s *program.Symbol) program.ID {
	for s.Decl != nil && s.Decl.Same != facts.None {
		s = c.Symbols[s.Pkg.ID(s.Decl.Same)]
	}
	return s.ID
}

// canGo tells whether a constant may be deleted. The zero value needs no code to appear.
func (c *context) canGo(s *program.Symbol) bool {
	return s.Handwritten() && !s.File.Constrained && !c.IsPublic(s) && !c.Names[s.Decl.Name] && !s.Decl.Zero
}

// constantUses lists the places where production code compares something with a constant, and
// tells whether any code uses it as a value, and whether production code does. There are none
// if all of them ask for more or less, as in `tok > operatorBegin`, or only list what is allowed: then no
// branch belongs to the constant.
func (c *context) constantUses(s *program.Symbol) (checks []string, used, inProduction bool) {
	exact := false
	for _, i := range s.In {
		r := &c.Refs[i]
		if from := r.From; from != program.None && c.Symbols[from].Decl != nil && c.Symbols[from].Decl.Same != facts.None {
			continue // a second name
		}
		switch r.Access {
		case facts.Assertion:
		case facts.Compared, facts.Ordered, facts.Listed:
			if !r.Test && !c.describes(r.From, s) {
				exact = exact || r.Access == facts.Compared
				checks = append(checks, refPlace(r))
			}
		default:
			used = true
			inProduction = inProduction || !r.Test
		}
	}
	if !exact {
		checks = nil
	}
	return checks, used, inProduction
}

// describes tells whether a function is the String method of the type of a constant, or another one
// that puts its values into words. It has to know all of them.
func (c *context) describes(fn program.ID, s *program.Symbol) bool {
	if fn == program.None || c.Symbols[fn].Parent == program.None || c.Symbols[c.Symbols[fn].Parent].Name != s.Decl.Type {
		return false
	}
	return slices.Contains([]string{"String", "GoString", "MarshalText", "MarshalJSON", "MarshalYAML"}, c.Symbols[fn].Decl.Name)
}

func (c *context) unproduced(s *program.Symbol, checks []string, produced []program.ID) *diag.Finding {
	name := "`" + c.Display(s.ID) + "`"
	f := &diag.Finding{
		Key: s.Name, At: c.At(s.ID),
		Message:  fmt.Sprintf("code checks for %s, but nothing ever has that value", name),
		Evidence: []string{"checked at " + firstPlaces(checks), "values of its type that the code uses: " + listed(c.quoted(produced))},
		Fix:      fmt.Sprintf("delete %s with the branches that handle it; or use it where the case arises", name),
		LegitIf:  "the code that produces it is about to come",
	}
	if s.Decl.Group != 0 && s.Decl.CutEnd == 0 { // the values of its group depend on their places
		f.Fix = fmt.Sprintf("delete the branches that handle %s, and write `_` in its place if the constants below must keep their values; or use it where the case arises", name)
	}
	return f
}

// findWholeReads finds the types whose values something reads as a whole. The fields of the first
// set take part in a comparison or in a map key, for all that is known. Those of the second
// are at hand for code that prints or encodes values, which leaves unexported fields alone.
func (c *context) findWholeReads() wholeReads {
	opened := c.openedInterfaces()
	compared := c.spread(func(_ *program.Package, v facts.Conversion) bool {
		return (v.Empty || v.TypeArg) && !v.Behind && !c.carried(v)
	}, true)
	encoded := c.spread(func(pkg *program.Package, v facts.Conversion) bool {
		return (v.Empty || v.TypeArg) && !c.carried(v) || c.isOpened(pkg, v, opened)
	}, false)
	return wholeReads{compared, encoded}
}

// carried: the value only goes from one place to another.
func (c *context) carried(v facts.Conversion) bool {
	return models.Match(c.models.Values.Carriers, v.Into) || models.Match(c.models.Values.Messages, v.Foreign)
}

// openedInterfaces names the interfaces whose values become an any somewhere.
func (c *context) openedInterfaces() map[string]bool {
	opened := map[string]bool{}
	for _, pkg := range c.Packages {
		for _, name := range pkg.Opened {
			opened[name] = true
		}
	}
	return opened
}

func (c *context) isOpened(pkg *program.Package, v facts.Conversion, opened map[string]bool) bool {
	return opened[v.Foreign] || v.Interface != facts.None && opened[c.Symbols[pkg.ID(v.Interface)].Name]
}

// spread collects the types of the conversions that match, and all types that their values
// can hold, see markHeld.
func (c *context) spread(match func(*program.Package, facts.Conversion) bool, compared bool) map[program.ID]bool {
	out := map[program.ID]bool{}
	for _, pkg := range c.Sorted() {
		if compared {
			for _, k := range slices.Concat(pkg.Compared, pkg.TestCompared) {
				c.markHeld(pkg.ID(k), out, compared)
			}
		}
		for _, v := range pkg.Conversions {
			if match(pkg, v) {
				c.markHeld(pkg.ID(v.Type), out, compared)
			}
		}
	}
	return out
}

// filledTypes finds the types that a pointer handed to unknown code may fill, such as those that
// json.Unmarshal reaches.
func (c *context) filledTypes() map[program.ID]bool {
	return c.spread(func(pkg *program.Package, v facts.Conversion) bool {
		return v.Empty && v.Pointer && (v.Into == "" || models.Match(c.models.Config.Decoders, v.Into) || models.Match(c.models.Config.Formats, v.Into)) ||
			v.TypeArg && !models.Match(c.models.Values.Carriers, v.Into)
	}, false)
}
