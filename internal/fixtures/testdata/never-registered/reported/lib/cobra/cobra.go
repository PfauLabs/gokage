// Package cobra has what the project needs of the real one.
package cobra

type Command struct {
	Use string
	Run func(cmd *Command, args []string)
}

func (c *Command) AddCommand(...*Command)  {}
func (c *Command) Execute() error          { return nil }
func (c *Command) MarkFlagRequired(string) {}
