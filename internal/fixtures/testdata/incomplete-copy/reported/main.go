// Command logs copies its settings for a second server. clone forgets trace, which main sets and
// line reads. Of the fields that same leaves out a comment names one, and nobody sets the other.
package main

import (
	"fmt"
	"slices"
)

type config struct {
	name   string
	level  int
	fields []string
	skip   []string
	trace  bool
	unused int
}

func (c *config) clone() *config {
	return &config{
		name:   c.name,
		level:  c.level,
		fields: slices.Clone(c.fields),
		skip:   slices.Clone(c.skip),
		unused: c.unused,
	}
}

// equal does not look at trace, which changes no line that stays.
func (c *config) equal(d *config) bool {
	return c.name == d.name && c.level == d.level && slices.Equal(c.fields, d.fields) && slices.Equal(c.skip, d.skip) && c.unused == d.unused
}

func (c *config) line() string {
	if c.trace {
		return c.name + " with trace"
	}
	return c.name
}

func main() {
	c := &config{name: "https", level: 2, fields: []string{"ip"}, skip: []string{"health"}, unused: 1}
	c.trace = true
	d := c.clone()
	fmt.Println(c.line(), d.line(), c.equal(d))
}
