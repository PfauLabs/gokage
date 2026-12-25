// Package count has a test package of its own, which sees unexported code through
// export_test.go.
package count

// Counter counts.
type Counter struct{ n, resets int }

// Add counts n more.
func (c *Counter) Add(n int) { c.n += limit(n) }

// Value is the sum.
func (c *Counter) Value() int { return c.n }

// limit has a user, and the test sees it as Limit.
func limit(n int) int { return min(n, 100) }

// Reset is called by the external test only.
func (c *Counter) Reset() { c.n, c.resets = 0, c.resets+1 }

// peak is only passed on by export_test.go.
func peak(values []int) int {
	top := 0
	for _, v := range values {
		top = max(top, v)
	}
	return top
}

// forgotten has no test either.
func (c *Counter) forgotten() int { return c.resets }
