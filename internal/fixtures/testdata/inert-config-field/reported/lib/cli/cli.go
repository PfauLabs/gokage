// Package cli has the part of the real one that the example needs.
package cli

// Flag is a flag of any type.
type Flag interface{ Names() []string }

// StringFlag is a flag with a text.
type StringFlag struct {
	Name        string
	Aliases     []string
	Usage       string
	Destination *string
	Action      func(*Context, string) error
}

// Names lists all names.
func (f *StringFlag) Names() []string { return append(f.Aliases, f.Name) }

// Context knows the values.
type Context struct{ values map[string]string }

// String gives the value of a flag.
func (c *Context) String(name string) string { return c.values[name] }

// FlagNames lists the flags that are set.
func (c *Context) FlagNames() (names []string) {
	for name := range c.values {
		names = append(names, name)
	}
	return names
}

// App is a program.
type App struct {
	Flags  []Flag
	Action func(*Context) error
}

// Run runs it.
func (a *App) Run(args []string) error { return a.Action(&Context{}) }
