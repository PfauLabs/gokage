// Package kingpin has the part of the real one that the example needs.
package kingpin

// Application is a program.
type Application struct{ flags []*FlagClause }

// FlagClause is a flag.
type FlagClause struct {
	name   string
	action func() error
}

// New makes one.
func New(name, help string) *Application { return &Application{} }

// Flag declares a flag.
func (a *Application) Flag(name, help string) *FlagClause {
	f := &FlagClause{name: name}
	a.flags = append(a.flags, f)
	return f
}

// Hidden leaves it out of the help.
func (f *FlagClause) Hidden() *FlagClause { return f }

// Action runs with the flag.
func (f *FlagClause) Action(action func() error) *FlagClause {
	f.action = action
	return f
}

// Bool gives its value.
func (f *FlagClause) Bool() *bool { return new(bool) }
