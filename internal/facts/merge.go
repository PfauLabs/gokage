package facts

import "slices"

// Merge joins the facts about the production files of a package with those about its test
// files, which come from two checks and so have keys of their own.
func Merge(prod, test *Package) *Package {
	index := map[string]Key{}
	for i, k := range prod.Keys {
		index[k] = Key(i)
	}
	moved := make([]Key, len(test.Keys))
	for i, k := range test.Keys {
		to, ok := index[k]
		if !ok {
			to = Key(len(prod.Keys))
			prod.Keys = append(prod.Keys, k)
		}
		moved[i] = to
	}
	key := func(k *Key) {
		if *k != None {
			*k = moved[*k]
		}
	}
	keys := func(ks []Key) {
		for i := range ks {
			key(&ks[i])
		}
	}
	signatures := func(ms []Signature) {
		for i := range ms {
			key(&ms[i].Decl)
		}
	}
	files := int32(len(prod.Files))

	prod.Files = append(prod.Files, test.Files...)
	for _, path := range slices.Concat(test.Imports, test.TestImports) {
		if !slices.Contains(prod.Imports, path) && !slices.Contains(prod.TestImports, path) {
			prod.TestImports = append(prod.TestImports, path)
		}
	}
	slices.Sort(prod.TestImports)
	for _, d := range test.Decls {
		key(&d.Key)
		key(&d.Parent)
		key(&d.Same)
		keys(d.Exposes)
		d.Pos.File += files
		prod.Decls = append(prod.Decls, d)
	}
	for _, r := range test.Refs {
		key(&r.From)
		key(&r.To)
		key(&r.For)
		r.File += files
		prod.Refs = append(prod.Refs, r)
	}
	for _, t := range test.Types {
		key(&t.Key)
		signatures(t.Methods)
		keys(t.Reach)
		keys(t.Holds)
		prod.Types = append(prod.Types, t)
	}
	for _, i := range test.Interfaces {
		key(&i.Key)
		signatures(i.Methods)
		keys(i.Embeds)
		prod.Interfaces = append(prod.Interfaces, i)
	}
	for _, methods := range test.Asked {
		signatures(methods)
	}
	prod.Asked = append(prod.Asked, test.Asked...)
	for _, v := range test.Blanks {
		keys(v.Uses)
		key(&v.Type)
		v.File += files
		prod.Blanks = append(prod.Blanks, v)
	}
	for _, c := range test.Conversions {
		key(&c.From)
		key(&c.Type)
		key(&c.Interface)
		key(&c.Taker)
		if c.File >= 0 {
			c.File += files
		}
		prod.Conversions = append(prod.Conversions, c)
	}
	for _, n := range test.Narrowings {
		key(&n.Iface)
		signatures(n.Methods)
		prod.Narrowings = append(prod.Narrowings, n)
	}
	prod.Opened = append(prod.Opened, test.Opened...)
	for i := range test.Channels {
		key(&test.Channels[i].Var)
		test.Channels[i].Pos.File += files
	}
	prod.Channels = append(prod.Channels, test.Channels...)
	for i := range test.Registered {
		key(&test.Registered[i].Var)
		test.Registered[i].Pos.File += files
	}
	prod.Registered = append(prod.Registered, test.Registered...)
	for i := range test.ContextKeys {
		key(&test.ContextKeys[i].Type)
		key(&test.ContextKeys[i].Named)
		test.ContextKeys[i].Pos.File += files
	}
	prod.ContextKeys = append(prod.ContextKeys, test.ContextKeys...)
	keys(test.TestCompared)
	prod.TestCompared = append(prod.TestCompared, test.TestCompared...)
	for _, f := range test.Forwards {
		key(&f.Func)
		key(&f.Target)
		prod.Forwards = append(prod.Forwards, f)
	}
	for _, t := range test.Tests {
		key(&t.Func)
		prod.Tests = append(prod.Tests, t)
	}
	keys(test.Made)
	prod.Made = append(prod.Made, test.Made...)
	foreign := int32(len(prod.Foreign))
	prod.Foreign = append(prod.Foreign, test.Foreign...)
	for _, c := range test.Calls {
		key(&c.From)
		c.Callee += foreign
		c.File += files
		prod.Calls = append(prod.Calls, c)
	}
	mergeCalls(prod, test, moved, files, foreign)
	prod.Names = append(prod.Names, test.Names...)
	prod.Linked = append(prod.Linked, test.Linked...)
	return prod
}

// mergeCalls moves the call graph of the tests behind that of the production code.
func mergeCalls(prod, test *Package, moved []Key, files, foreign int32) {
	procs, slots := int32(len(prod.Procs)), int32(len(prod.Slots))
	prod.Slots = append(prod.Slots, test.Slots...)
	// A slice of targets may belong to a site and to a flow, so each gets a moved copy.
	targets := func(ts []Target) []Target {
		ts = slices.Clone(ts)
		for i := range ts {
			t := &ts[i]
			switch {
			case t.Func != 0:
				t.Func = moved[t.Func-1] + 1
			case t.Method != 0:
				t.Method = moved[t.Method-1] + 1
			case t.Proc != 0:
				t.Proc += procs
			case t.Foreign != 0:
				t.Foreign += foreign
			case t.Slot != 0:
				t.Slot += slots
			}
		}
		return ts
	}
	for _, p := range test.Procs {
		if p.Func != None {
			p.Func = moved[p.Func]
		}
		if p.Outer >= 0 {
			p.Outer += procs
		}
		if p.File >= 0 {
			p.File += files
		}
		prod.Procs = append(prod.Procs, p)
	}
	for _, s := range test.Sites {
		s.Proc += procs
		s.Targets = targets(s.Targets)
		for i := range s.Args {
			s.Args[i].Targets = targets(s.Args[i].Targets)
		}
		if s.File >= 0 {
			s.File += files
		}
		prod.Sites = append(prod.Sites, s)
	}
	for _, f := range test.Flows {
		f.Slot += slots
		f.From = targets(f.From)
		prod.Flows = append(prod.Flows, f)
	}
}
