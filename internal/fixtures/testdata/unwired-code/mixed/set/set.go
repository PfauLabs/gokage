// Package set is for others.
package set

// Of makes a set.
func Of(items ...string) map[string]bool {
	out := map[string]bool{}
	for _, item := range items {
		out[item] = true
	}
	return out
}
