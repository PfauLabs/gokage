// Package proto is a module that the server requires and the agent does not.
package proto

import "strings"

// Topic is written out again in the agent.
func Topic(parts []string) string {
	path := strings.ToLower(strings.Join(parts, "/"))
	if path == "" {
		return "/"
	}
	if path == "all" {
		return "#"
	}
	return "/" + path + "/"
}
