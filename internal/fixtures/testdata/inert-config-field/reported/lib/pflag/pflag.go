// Package pflag has the part of the real one that the example needs.
package pflag

// Value is what a flag is set to.
type Value interface {
	String() string
	Set(string) error
	Type() string
}

// Flag is one flag.
type Flag struct {
	Name    string
	Value   Value
	Changed bool
}

// FlagSet holds flags.
type FlagSet struct{ flags map[string]*Flag }

func (f *FlagSet) add(name string) { f.flags[name] = &Flag{Name: name} }

// Bool declares a flag.
func (f *FlagSet) Bool(name string, value bool, usage string) *bool {
	f.add(name)
	return &value
}

// Int declares a flag.
func (f *FlagSet) Int(name string, value int, usage string) *int {
	f.add(name)
	return &value
}

// String declares a flag.
func (f *FlagSet) String(name, value, usage string) *string {
	f.add(name)
	return &value
}

// BoolVar declares a flag.
func (f *FlagSet) BoolVar(p *bool, name string, value bool, usage string) {
	f.add(name)
	*p = value
}

// StringVar declares a flag.
func (f *FlagSet) StringVar(p *string, name, value, usage string) {
	f.add(name)
	*p = value
}

// Lookup finds a flag.
func (f *FlagSet) Lookup(name string) *Flag { return f.flags[name] }

// Changed tells whether somebody has set the flag.
func (f *FlagSet) Changed(name string) bool { return f.flags[name].Changed }

// GetBool gives the value of a flag.
func (f *FlagSet) GetBool(name string) (bool, error) { return f.flags[name].Changed, nil }

// GetInt gives the value of a flag.
func (f *FlagSet) GetInt(name string) (int, error) { return len(name), nil }

// GetString gives the value of a flag.
func (f *FlagSet) GetString(name string) (string, error) { return f.flags[name].Value.String(), nil }

// MarkDeprecated says so.
func (f *FlagSet) MarkDeprecated(name, message string) error { return nil }

// MarkHidden leaves it out of the help.
func (f *FlagSet) MarkHidden(name string) error { return nil }

// Visit goes over the flags that are set.
func (f *FlagSet) Visit(fn func(*Flag)) {
	for _, flag := range f.flags {
		fn(flag)
	}
}
