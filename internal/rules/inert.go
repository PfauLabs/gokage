package rules

import (
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
	"github.com/PfauLabs/gokage/models"
)

var configTags = []string{"json", "yaml", "toml", "mapstructure", "env", "envconfig", "koanf", "hcl", "ini", "long", "help", "arg"}

// configNames are endings of type names that mean configuration when the format does not.
var configNames = []string{"config", "configuration", "settings", "options", "opts", "conf", "preferences", "prefs"}

// remark finds fields of a file that are for people.
var remark = regexp.MustCompile(`^(?i:api_?version|notes?|description|copyright|licen[cs]e|comments?|info|authors?|maintainers?)$`)

// inert is a setting that nothing reads.
type inert struct {
	s      *program.Symbol
	owner  program.ID
	via    string
	uses   fieldUse
	strict bool
}

// inertConfigField reports fields that a configuration file, the environment or a flag fills
// and that nothing reads, and flags that fill nothing.
func inertConfigField(c *context) []*diag.Finding {
	types := c.findConfigTypes()
	flags := c.flags()
	readInTwin := c.twinReads(types.loaded)
	var found []inert
	isInert := map[program.ID]bool{}
	for _, s := range c.Symbols {
		if s.Decl == nil || s.Decl.Kind != facts.Field || !s.Handwritten() || s.Decl.Kept || s.Decl.Unused || s.Parent == program.None || c.IsPublic(s) || c.UsedUnseen(s) {
			continue
		}
		if remark.MatchString(s.Decl.Name) || strings.Contains(s.Decl.Tag, ",inline") || strings.Contains(s.Decl.Tag, ",remain") || isCommand(s.Decl) {
			continue // for whoever reads the file, whatever else is in it, or a command that the library runs
		}
		owner := c.structOf(s)
		uses := c.fieldUses(s)
		via := types.loaded[owner]
		if c.Symbols[owner].Decl.Planned || uses.read || via == "" && uses.flag == "" || s.Decl.Embedded {
			continue
		}
		if types.whole[owner] || types.written[owner] && (types.filled[owner] || !c.onlyDefaults(s)) {
			continue
		}
		if types.strict[owner] && slices.Contains([]string{"any", "interface{}"}, s.Decl.Type) {
			continue // it takes whatever there is, so that the decoder does not refuse the key
		}
		if uses.flag == "" && !filledByName(s.Decl) || hasOwnFields(c, s) {
			continue
		}
		if uses.flag != "" {
			if flags.readsField(s.ID, uses.flag) {
				continue // `cmd.Flags().GetString("name")` reads the flag and not the field
			}
			via = uses.flag
		} else if types.foreign(c, owner, settingName(s.Decl)) || readInTwin(owner, settingName(s.Decl)) || c.isPicked(s) {
			continue // the same data is also decoded elsewhere, and read there
		}
		found = append(found, inert{s, owner, via, uses, types.strict[owner]})
		isInert[s.ID] = true
	}
	holders := c.holders()
	out := slices.Concat(flags.inert(), c.settings().inert())
	for _, f := range found {
		if onlyIn(holders[f.owner], isInert) {
			continue
		}
		out = append(out, c.inertField(f))
	}
	return out
}

// isCommand: the library runs what the field holds or one of its commands, as kong and go-flags do.
func isCommand(d *facts.Decl) bool {
	_, kong := reflect.StructTag(d.Tag).Lookup("cmd")
	_, goFlags := reflect.StructTag(d.Tag).Lookup("command")
	return kong || goFlags
}

// holders lists the fields that a value of a type can be in. A struct that holds itself says
// nothing about that.
func (c *context) holders() map[program.ID][]program.ID {
	out := map[program.ID][]program.ID{}
	for _, s := range c.Symbols {
		if s.Decl != nil && s.Decl.Kind == facts.Field && s.Parent != program.None {
			for _, k := range s.Decl.Exposes {
				if id := s.Pkg.ID(k); id != c.structOf(s) {
					out[id] = append(out[id], s.ID)
				}
			}
		}
	}
	return out
}

// onlyIn tells whether findings cover all holders of a struct, and with them its own fields.
func onlyIn(holders []program.ID, reported map[program.ID]bool) bool {
	return len(holders) > 0 && !slices.ContainsFunc(holders, func(id program.ID) bool { return !reported[id] })
}

// twinReads finds settings that production code reads in another type for the same data: one
// that knows at least half of the settings of the owner.
func (c *context) twinReads(loaded map[program.ID]string) func(owner program.ID, setting string) bool {
	settings := map[program.ID]map[string]bool{} // and whether something reads them
	for _, s := range c.Symbols {
		if s.Decl == nil || s.Decl.Kind != facts.Field || s.Decl.Tag == "" || s.Parent == program.None {
			continue
		}
		owner := c.structOf(s)
		if loaded[owner] == "" {
			continue
		}
		if settings[owner] == nil {
			settings[owner] = map[string]bool{}
		}
		settings[owner][settingName(s.Decl)] = c.fieldUses(s).read
	}
	holds := map[program.ID]map[program.ID]bool{}
	for id := range settings {
		holds[id] = c.holds(id)
	}
	// Two parts of one configuration are no twins, however much they look alike.
	parts := func(a, b program.ID) bool {
		for _, whole := range holds {
			if whole[a] && whole[b] {
				return true
			}
		}
		return false
	}
	return func(owner program.ID, setting string) bool {
		for other, known := range settings {
			if other == owner || !known[setting] || parts(owner, other) {
				continue
			}
			shared := 0
			for name := range settings[owner] {
				if _, ok := known[name]; ok {
					shared++
				}
			}
			if shared >= 2 && 2*shared >= len(settings[owner]) {
				return true
			}
		}
		return false
	}
}

// holds lists a type and all types that a value of it can hold.
func (c *context) holds(id program.ID) map[program.ID]bool {
	held := map[program.ID]bool{}
	c.markHeld(id, held, false)
	return held
}

// settingName is the name of a field in the configuration.
func settingName(d *facts.Decl) string {
	_, name := setting(d)
	return name
}

// setting gives the tag of a field that decides, such as "json", and the name there.
func setting(d *facts.Decl) (tag, name string) {
	for _, key := range configTags {
		if value, ok := reflect.StructTag(d.Tag).Lookup(key); ok {
			if name, _, _ := strings.Cut(value, ","); name != "" {
				return key, name
			}
		}
	}
	return "", d.Name
}

// structOf finds the named type that a field belongs to, also through structs written in place.
func (c *context) structOf(field *program.Symbol) program.ID {
	owner := field.Parent
	for c.Symbols[owner].Decl.Kind == facts.Field {
		owner = c.Symbols[owner].Parent
	}
	return owner
}

// configTypes says what the project does with values of its types as a whole.
type configTypes struct {
	// loaded holds the function that fills the type from configuration.
	loaded map[program.ID]string
	// strict marks types whose decoder refuses keys that it does not know.
	strict map[program.ID]bool
	// written marks types that go back into a file, whole those that something else reads in
	// full: prints, compares or hands to code that gokage does not know.
	written, whole map[program.ID]bool
	// filled marks types that data in a general format fills, such as the answer of a server.
	filled map[program.ID]bool
	// answered marks types that data fills in a function that asks a server through others.
	answered map[program.ID]bool
	// ours marks types of a format that the project decides about: it sets settings, writes the
	// file or refuses unknown keys. named marks types that say that they are configuration, and
	// partial those that say that the code leaves some of it alone.
	ours, named, partial map[program.ID]bool
}

func (c *context) findConfigTypes() configTypes {
	set := func() map[program.ID]bool { return map[program.ID]bool{} }
	t := configTypes{map[program.ID]string{}, set(), set(), set(), set(), set(), set(), set(), set()}
	var roots, behind []program.ID
	known := c.models.Config
	opened := c.openedInterfaces()
	for _, pkg := range c.Sorted() {
		if pkg.TestSupport {
			continue
		}
		for _, k := range pkg.Compared {
			c.markHeld(pkg.ID(k), t.whole, false)
		}
		for _, v := range pkg.Conversions {
			id := pkg.ID(v.Type)
			if v.File >= 0 && pkg.Files[v.File].Test || id == program.None {
				continue
			}
			into := c.receivers(pkg, v)
			all := func(patterns []string) bool {
				return len(into) > 0 && !slices.ContainsFunc(into, func(name string) bool { return !models.Match(patterns, name) })
			}
			switch {
			case (all(known.Formats) || all(known.Documents)) && c.callsOneOf(pkg.ID(v.From), known.Servers):
				c.markHeld(id, t.filled, false)
			case all(known.Decoders) || all(known.Formats) && namedLikeConfig(c.Symbols[id]):
				if all(known.Formats) && c.asksServer(pkg.ID(v.From), 2) {
					c.markHeld(id, t.answered, false)
				}
				strict := c.decodesStrictly(pkg.ID(v.From), into[0]) || c.decodesStrictly(pkg.ID(v.Taker), into[0])
				roots = append(roots, id)
				own := all(known.Decoders) && !all(known.Documents)
				for id := range c.holds(id) {
					if t.loaded[id] == "" || into[0] < t.loaded[id] {
						t.loaded[id] = into[0]
					}
					t.strict[id] = t.strict[id] || strict
					t.ours[id] = t.ours[id] || own
				}
			case all(known.Formats):
				c.markHeld(id, t.filled, false)
			case all(known.Encoders):
				c.markHeld(id, t.written, false)
			case all(known.Shapes):
			case (v.Empty || v.TypeArg) && !c.carried(v):
				c.markHeld(id, t.whole, false)
			case c.isOpened(pkg, v, opened):
				behind = append(behind, id)
			}
		}
	}
	// What stands behind an interface may be printed. A service that keeps its configuration in a
	// field is no reason to take that for read.
	for _, id := range behind {
		if t.loaded[id] != "" {
			c.markHeld(id, t.whole, false)
		}
	}
	for _, root := range roots {
		held := c.holds(root)
		ours, named := false, false
		for id := range held {
			ours = ours || t.ours[id] || t.strict[id] || t.written[id] || c.isSet(c.Symbols[id])
			named = named || namedLikeConfig(c.Symbols[id])
		}
		for id := range held {
			t.ours[id] = t.ours[id] || ours
			t.named[id] = t.named[id] || named
			t.partial[id] = t.partial[id] || c.Symbols[root].Decl.Partial || c.Symbols[id].Decl.Partial
		}
	}
	return t
}

// foreign tells whether a setting may be there for another program: the project says that it
// leaves some of the file alone, writes the key for others, or does nothing that would make the
// format its own. A private type for a file is mostly there to read what another program keeps.
func (t *configTypes) foreign(c *context, owner program.ID, setting string) bool {
	private := !c.Exported(c.Symbols[owner]) && models.Match(slices.Concat(c.models.Config.Formats, c.models.Config.Documents), t.loaded[owner])
	return t.partial[owner] || !t.ours[owner] && (!t.named[owner] || t.answered[owner] || private || c.isAssigned(setting) || c.isDocument(owner))
}

// isDocument: with apiVersion and kind, the type follows the format of Kubernetes.
func (c *context) isDocument(owner program.ID) bool {
	has := func(name string) bool {
		return slices.ContainsFunc(c.Symbols[owner].Children, func(id program.ID) bool {
			d := c.Symbols[id].Decl
			return d.Kind == facts.Field && settingName(d) == name
		})
	}
	return has("apiVersion") && has("kind")
}

// receivers names the functions of libraries that get a converted value, directly or through
// functions of the project such as readFile(path, &config).
func (c *context) receivers(pkg *program.Package, v facts.Conversion) []string {
	if v.Into != "" || v.Taker == facts.None {
		return []string{v.Into}
	}
	var out []string
	seen := map[param]bool{}
	for stack := []param{{pkg.ID(v.Taker), int(v.Param)}}; len(stack) > 0; {
		at := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		d := c.Symbols[at.fn].Decl
		if seen[at] || d == nil || at.index >= len(d.Params) {
			continue
		}
		seen[at] = true
		out = append(out, d.Params[at.index].Into...)
		stack = append(stack, c.passedOn()[at]...)
	}
	slices.Sort(out)
	return out
}

// markHeld marks a type and the types that its values can hold. A comparison stops at pointers.
func (c *context) markHeld(id program.ID, marked map[program.ID]bool, compared bool) {
	if id == program.None || marked[id] {
		return
	}
	marked[id] = true
	if s := c.Symbols[id]; s.Type != nil {
		parts := s.Type.Reach
		if compared {
			parts = s.Type.Holds
		}
		for _, k := range parts {
			c.markHeld(s.Pkg.ID(k), marked, compared)
		}
	}
}

func namedLikeConfig(s *program.Symbol) bool {
	if s.Decl == nil {
		return false
	}
	name := strings.ToLower(s.Decl.Name)
	return slices.ContainsFunc(configNames, func(end string) bool { return strings.HasSuffix(name, end) })
}

// fieldUse is what the project does with a field or variable apart from setting it.
type fieldUse struct {
	// flag is the function that fills it from the command line.
	flag string
	// tests counts the reads of tests.
	tests int
	read  bool
	// again: some code looks at it to set it again, as in `if x.f == 0 { x.f = 5 }`.
	again bool
	// into lists fields that get a copy, which nothing reads.
	into []program.ID
}

func (c *context) fieldUses(s *program.Symbol) fieldUse { return c.usesOf(s, nil) }

// usesOf follows copies; path holds the fields that the value has gone through already.
func (c *context) usesOf(s *program.Symbol, path []program.ID) (u fieldUse) {
	for _, i := range s.In {
		r := &c.Refs[i]
		switch {
		case r.Access == facts.Write || r.Access == facts.Assertion:
		case r.Access == facts.Address && models.Match(c.models.Config.Flags, r.Into):
			u.flag = r.Into
		case r.Test:
			u.tests++
		case r.For != facts.None && r.Pkg.ID(r.For) == s.ID:
			u.again = true
		case slices.Contains(path, s.ID):
		case r.For != facts.None && !c.mayBeRead(c.Symbols[r.Pkg.ID(r.For)]) && !c.usesOf(c.Symbols[r.Pkg.ID(r.For)], append(path, s.ID)).read:
			if to := r.Pkg.ID(r.For); !slices.Contains(u.into, to) {
				u.into = append(u.into, to)
			}
		default:
			u.read = true
		}
	}
	return u
}

// filledByName tells whether decoders know the field.
func filledByName(d *facts.Decl) bool {
	tag := reflect.StructTag(d.Tag)
	for _, key := range configTags {
		if value, ok := tag.Lookup(key); ok {
			name, _, _ := strings.Cut(value, ",")
			return name != "-" && name != "$schema"
		}
	}
	return false
}

// hasOwnFields: the finding about a field in a nested struct says enough.
func hasOwnFields(c *context, s *program.Symbol) bool {
	return slices.ContainsFunc(s.Children, func(id program.ID) bool { return c.Symbols[id].Decl.Kind == facts.Field })
}

func (c *context) inertField(i inert) *diag.Finding {
	name := "`" + c.Display(i.s.ID) + "`"
	f := &diag.Finding{
		Key: i.s.Name, At: c.At(i.s.ID),
		Message:  fmt.Sprintf("configuration field %s is filled in but never read", name),
		Evidence: []string{fmt.Sprintf("`%s` fills it, and no production code reads it", i.via)},
		Fix:      fmt.Sprintf("read %s where the setting should take effect, or delete the field and its documentation", name),
		LegitIf:  name + " is accepted only so that older configurations keep working",
	}
	switch {
	case i.uses.flag != "":
		f.Fix = fmt.Sprintf("read %s where the flag should take effect; %s", name, keepFlag)
		f.LegitIf = name + " is accepted only so that older scripts keep working"
	case i.strict:
		f.Fix = fmt.Sprintf("read %s where the setting should take effect, or warn whoever sets it; the decoder refuses unknown keys, so without the field a file that has the key fails to load", name)
	}
	if i.uses.again {
		f.Evidence[0] = fmt.Sprintf("`%s` fills it, and the code that reads it only sets it again", i.via)
	}
	if len(i.uses.into) > 0 {
		f.Evidence = append(f.Evidence, "its value only goes to "+listed(c.quoted(i.uses.into))+", which no production code reads either")
	}
	if i.uses.tests > 0 {
		f.Evidence = append(f.Evidence, "only tests read it, "+diag.Counted(i.uses.tests, "time"))
	}
	return f
}

// onlyDefaults tells whether production code gives the field nothing but fixed values. What it
// finds out and writes down is a record for people, even if no code reads it.
func (c *context) onlyDefaults(s *program.Symbol) bool {
	return !slices.ContainsFunc(s.In, func(i int32) bool {
		r := &c.Refs[i]
		return r.Access == facts.Write && !r.Test && !r.Fixed
	})
}

// callsOneOf tells whether a function calls one of these of a library.
func (c *context) callsOneOf(fn program.ID, patterns []string) bool {
	return fn != program.None && slices.ContainsFunc(c.foreignCalls()[fn], func(name string) bool { return models.Match(patterns, name) })
}

// asksServer tells whether a function gets the answer of a server, from a library or from other
// functions of the project.
func (c *context) asksServer(fn program.ID, depth int) bool {
	return c.callsOneOf(fn, c.models.Config.Servers) || depth > 0 && fn != program.None && slices.ContainsFunc(c.Symbols[fn].Out, func(i int32) bool {
		to := c.Symbols[c.Refs[i].To]
		return to.Decl != nil && (to.Decl.Kind == facts.Func || to.Decl.Kind == facts.Method) && c.asksServer(to.ID, depth-1)
	})
}

// decodesStrictly tells whether a function that calls the decoder makes it refuse unknown keys.
func (c *context) decodesStrictly(fn program.ID, decoder string) bool {
	return fn != program.None && slices.ContainsFunc(c.foreignCalls()[fn], func(name string) bool {
		// KnownFields of a decoder says nothing about yaml.Unmarshal beside it.
		of, _, isMethod := strings.Cut(name, "Decoder).")
		return models.Match(c.models.Config.Strict, name) && (!isMethod || strings.HasPrefix(decoder, of+"Decoder)."))
	})
}

// isSet tells whether production code gives a field of the type a value.
func (c *context) isSet(s *program.Symbol) bool {
	return slices.ContainsFunc(s.Children, func(id program.ID) bool {
		return c.isSet(c.Symbols[id]) || slices.ContainsFunc(c.Symbols[id].In, func(i int32) bool {
			return c.Refs[i].Access == facts.Write && !c.Refs[i].Test
		})
	})
}

// isAssigned tells whether some code writes text with a value for the key.
func (c *context) isAssigned(key string) bool {
	return slices.ContainsFunc(c.Packages, func(pkg *facts.Package) bool {
		_, found := slices.BinarySearch(pkg.Assigned, key)
		return found
	})
}

// isPicked tells whether some code takes the setting out of decoded data without a named type.
// Many maps have a key such as "name", so that a single word counts in the package of the field only.
func (c *context) isPicked(s *program.Symbol) bool {
	tag, name := setting(s.Decl)
	return slices.ContainsFunc(c.Sorted(), func(pkg *program.Package) bool {
		has := func(key string) bool {
			_, found := slices.BinarySearch(pkg.Picked, key)
			return found
		}
		return !pkg.TestSupport && (has(tag+":"+name) || (pkg == s.Pkg || len(words(name)) > 1) && has(name))
	})
}
