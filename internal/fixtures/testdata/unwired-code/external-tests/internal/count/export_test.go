package count

var (
	Limit = limit
	Peak  = peak
)

// Resets is a method that exists for tests only.
func (c *Counter) Resets() int { return c.resets }
