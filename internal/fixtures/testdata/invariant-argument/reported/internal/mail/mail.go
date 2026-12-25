// Package mail writes mail.
package mail

import (
	"errors"
	"fmt"
	"io"
	"strings"
)

// Client writes to Out.
type Client struct {
	Out  io.Writer
	loud bool
}

// Narrow is a width.
const Narrow = 0

// Bounds holds limits.
type Bounds struct{ Min, Max int }

// Send is never asked to send a draft.
func Send(c *Client, to, text string, draft bool) error {
	if draft {
		return errors.New("drafts stay here")
	}
	_, err := fmt.Fprintln(c.Out, to, text)
	return err
}

// Preview has a hook that nobody sets.
func Preview(c *Client, to string, decorate func(string) string) {
	if decorate != nil {
		to = decorate(to)
	}
	fmt.Fprintln(c.Out, to)
}

// Trace takes more that nobody passes.
func Trace(c *Client, event string, tags ...string) {
	if len(tags) > 0 {
		event += strings.Join(tags, ",")
	}
	fmt.Fprintln(c.Out, event, c.loud)
}

// Header gets the same text each time, and reads well like that.
func Header(c *Client, key, value string) { fmt.Fprintf(c.Out, "%s: %s\n", key, value) }

// Pad gets a constant with a name, which may change.
func Pad(c *Client, width int) {
	if width > 0 {
		fmt.Fprint(c.Out, strings.Repeat(" ", width))
	}
}

// SetLoud is a setter.
func (c *Client) SetLoud(on bool) { c.loud = on }

// Thread calls itself with more of the same prefix, so only the first call counts, and one is
// too few.
func Thread(c *Client, names []string, prefix string) {
	if len(names) == 0 {
		return
	}
	fmt.Fprintln(c.Out, prefix+names[0])
	Thread(c, names[1:], prefix)
}

// Quote gets two values.
func Quote(c *Client, text string, depth int) {
	fmt.Fprintln(c.Out, strings.Repeat("> ", depth)+text)
}

// Limit gets bounds with nothing in them, which may be the usual ones.
func Limit(c *Client, b Bounds) {
	if b.Max > b.Min {
		fmt.Fprintln(c.Out, b.Min, b.Max)
	}
}

// Clamp keeps n between two ends, and would be odd with one of them.
func Clamp(n, lo, hi int) int { return min(max(n, lo), hi) }

// Skip has a branch for a number that never comes.
func Skip(c *Client, text string, lines int) {
	if lines > 0 {
		text = strings.Join(strings.Split(text, "\n")[lines:], "\n")
	}
	fmt.Fprintln(c.Out, text)
}

// Indent only counts with its number, so 0 is as good as any other.
func Indent(c *Client, text string, by int) {
	fmt.Fprintln(c.Out, strings.Repeat(" ", by+1)+text)
}

// PrintPage has the shape of PrintFullPage, which gets both values.
func PrintPage(c *Client, name string, wide bool) { fmt.Fprintln(c.Out, name, wide) }

// PrintFullPage prints more.
func PrintFullPage(c *Client, name string, wide bool) { fmt.Fprintln(c.Out, name, wide, c.loud) }

// Closed is an event.
type Closed struct{}

// Notify tells about an event. What it says is its type.
func Notify(c *Client, event any) { fmt.Fprintf(c.Out, "%T", event) }
