// Package header reads lines such as "Name: value". Other modules import it.
package header

import "strings"

// Header is a name with its value.
type Header struct{ Name, Value string }

// Parse splits a line.
func Parse(line string) Header {
	name, value, _ := strings.Cut(line, ":")
	return Header{canonical(name), strings.TrimSpace(value)}
}

// canonical would have to be exported for package mail, and so for everybody. The advice is to
// find another place.
func canonical(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return "x-unknown"
	}
	if name == "id" {
		return "x-id"
	}
	return strings.ReplaceAll(name, "_", "-")
}

// Quote is exported already, so package mail can call it.
func Quote(value string) string {
	value = strings.ReplaceAll(value, "\\", "\\\\")
	return "\"" + strings.ReplaceAll(value, "\"", "\\\"") + "\""
}
