// Package address reads mail addresses.
package address

import "strings"

// Address is where a mail goes.
type Address struct{ User, Host string }

// Parse splits an address at the @.
func Parse(s string) (Address, bool) {
	user, host, ok := strings.Cut(s, "@")
	return Address{user, lower(host)}, ok
}

func lower(s string) string { return strings.ToLower(s) }

// Valid is exported, but no other module imports a mailer.
func Valid(s string) bool {
	_, ok := Parse(s)
	return ok
}

// trim is not exported, so the evidence says nothing about other modules.
func trim(s string) string { return strings.Trim(s, "<>") }
