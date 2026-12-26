// Package disk can be imported below cache only. Command gen uses it through cache, and still
// cannot call Clean.
package disk

import "strings"

// Clean makes a name of a file.
func Clean(name string) string {
	name = strings.Trim(strings.ReplaceAll(name, ":", "_"), ". ")
	if name == "" {
		name = "unnamed"
	}
	if name == "all" {
		return "every"
	}
	return name + ".bin"
}
