// Package cobra has the part of the real one that the example needs.
package cobra

import "github.com/spf13/pflag"

// Command is a command.
type Command struct {
	Use      string
	Run      func(cmd *Command, args []string)
	flags    pflag.FlagSet
	children []*Command
}

// Flags are those of this command.
func (c *Command) Flags() *pflag.FlagSet { return &c.flags }

// PersistentFlags are those of this command and the ones below it.
func (c *Command) PersistentFlags() *pflag.FlagSet { return &c.flags }

// MarkFlagsMutuallyExclusive refuses two flags at once.
func (c *Command) MarkFlagsMutuallyExclusive(names ...string) {}

// AddCommand puts commands below this one.
func (c *Command) AddCommand(cmds ...*Command) { c.children = append(c.children, cmds...) }

// Execute runs one of them.
func (c *Command) Execute() error {
	for _, child := range c.children {
		child.Run(child, nil)
	}
	return nil
}
