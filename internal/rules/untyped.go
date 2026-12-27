package rules

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
	"github.com/PfauLabs/gokage/models"
)

// minKeys is the number of keys from which a struct is shorter than the assertions.
const minKeys = 3

// fieldName is a key that people would make the name of a field. Others, such as the name of a
// package with its path, are entries of a map.
var fieldName = regexp.MustCompile(`^[$@]?[A-Za-z_][A-Za-z0-9_-]*$`)

// openMap is a variable as one function uses it.
type openMap struct {
	*facts.OpenMap
	pkg *program.Package
}

// mapUses knows where the maps of the program are used.
type mapUses struct {
	*context
	params map[param]openMap
	// decoded counts the calls of a function with a map that a decoder has filled or that came the
	// same way.
	decoded map[program.ID]int
	// open has the parameters for which some caller gives a map that has to stay one.
	open map[param]bool
	// vars are the variables of packages.
	vars map[program.ID][]openMap
}

// untypedJSON reports maps that a decoder fills and the code reads by fixed keys only.
func untypedJSON(c *context) []*diag.Finding {
	uses := &mapUses{context: c, params: map[param]openMap{}, decoded: map[program.ID]int{}, open: map[param]bool{}, vars: map[program.ID][]openMap{}}
	var decoded []openMap
	for _, pkg := range c.Sorted() {
		for i := range pkg.OpenMaps {
			m := openMap{&pkg.OpenMaps[i], pkg}
			if m.Decoder != "" || m.Param >= 0 {
				for _, into := range m.Into {
					uses.decoded[pkg.ID(into.Func)]++
					if m.Open && into.Path == "" {
						uses.open[param{pkg.ID(into.Func), int(into.Param)}] = true
					}
				}
			}
			if m.Param >= 0 {
				uses.params[param{pkg.ID(m.Func), int(m.Param)}] = m
			}
			if m.Var != facts.None {
				uses.vars[pkg.ID(m.Var)] = append(uses.vars[pkg.ID(m.Var)], m)
			}
			if models.Match(c.models.Decoding.Maps, m.Decoder) && maintained(pkg, m.Pos.File) {
				decoded = append(decoded, m)
			}
		}
	}
	var out []*diag.Finding
	done := map[program.ID]bool{}
	for _, m := range decoded {
		if m.Var != facts.None {
			id := m.pkg.ID(m.Var)
			if done[id] || c.IsPublic(c.Symbols[id]) {
				continue
			}
			done[id] = true
		}
		if f := uses.fixedKeys(m); f != nil {
			out = append(out, f)
		}
	}
	return numbered(out) // one function may do the same twice
}

// fixedKeys follows a map to all places that read it. The finding is nil if one of them needs
// a map, or finds values of several types under one key.
func (u *mapUses) fixedKeys(m openMap) *diag.Finding {
	types := map[string]string{}
	var through []string
	open := false
	seen := map[*facts.OpenMap]bool{}
	var follow func(m openMap, at string)
	follow = func(m openMap, at string) {
		if seen[m.OpenMap] {
			return
		}
		seen[m.OpenMap] = true
		if at != "" && m.Open {
			return // the field can be a map
		}
		open = open || m.Open || m.Fallback
		for _, k := range m.Keys {
			known, ok := types[at+k.Path]
			open = open || k.Type == "" || ok && known != k.Type
			types[at+k.Path] = k.Type
		}
		if len(seen) > 1 && len(m.Keys) > 0 {
			through = append(through, "`"+u.Display(m.pkg.ID(m.Func))+"`")
		}
		for _, into := range m.Into {
			next, ok := u.params[param{m.pkg.ID(into.Func), int(into.Param)}]
			if into.Path != "" {
				if ok {
					follow(next, at+into.Path+".")
				}
				continue
			}
			open = open || !ok || u.open[param{m.pkg.ID(into.Func), int(into.Param)}] || u.shared(m.pkg.ID(into.Func)) // it reads no key, is no function we know, or gets other maps too
			if ok {
				follow(next, at)
			}
		}
		if m.Var != facts.None {
			for _, other := range u.vars[m.pkg.ID(m.Var)] {
				follow(other, at)
			}
		}
	}
	follow(m, "")
	var keys []string
	for _, path := range slices.Sorted(maps.Keys(types)) {
		parts := strings.Split(strings.ReplaceAll(path, "[]", ""), ".")
		if !strings.HasSuffix(path, "[]") && !slices.ContainsFunc(parts, func(p string) bool { return !fieldName.MatchString(p) }) {
			keys = append(keys, path)
		}
	}
	if open || len(keys) < minKeys || severalShapes(keys) {
		return nil
	}
	from := holder(m.pkg, m.Func)
	f := &diag.Finding{
		Key: fmt.Sprintf("%s %s %s", from, m.Name, strings.Join(keys, ",")), At: program.Place(m.pkg, m.Pos),
		Message:  fmt.Sprintf("`%s` decodes into `%s`, and the code only reads %d fixed keys of it", u.Short(from), m.Name, len(keys)),
		Evidence: []string{fmt.Sprintf("`%s` fills it", m.Decoder), "the keys are " + listed(quotedTexts(keys))},
		Fix:      "decode into a struct with these fields, and drop the type assertions",
		LegitIf:  "the data comes in several shapes, so that no struct fits all of them",
	}
	if len(through) > 0 {
		f.Evidence = append(f.Evidence, "it is read in "+listed(sortedSet(through)))
	}
	return f
}

// severalShapes tells whether the code looks for the same things in several places, as in `email`, `user.email`
// and `account.email`: at two names in an object and in one inside of it, or at one in three places.
func severalShapes(keys []string) bool {
	again := 0
	for _, key := range keys {
		dot := strings.LastIndexByte(key, '.')
		at, name := key[:max(dot, 0)], key[dot+1:]
		for ; at != ""; at = at[:max(strings.LastIndexByte(at, '.'), 0)] {
			if strings.HasSuffix(at, "[]") {
				break // the elements of a list are other things
			}
			if slices.Contains(keys, strings.TrimPrefix(at[:max(strings.LastIndexByte(at, '.'), 0)]+"."+name, ".")) {
				again++
				break
			}
		}
	}
	return again > 1
}

// shared tells whether a function gets maps that no decoder in the calling function has filled, so
// that a struct would not do for all of its callers.
func (u *mapUses) shared(fn program.ID) bool {
	calls := 0
	for _, call := range u.calls()[fn] {
		if !call.test {
			calls++
		}
	}
	return calls > u.decoded[fn]
}

func quotedTexts(texts []string) []string {
	out := slices.Clone(texts)
	for i := range out {
		out[i] = "`" + strings.ReplaceAll(out[i], "`", "'") + "`"
	}
	return out
}
