// Package session is internal, but the package at the root hands out two of its types.
package session

// Session is the target of an alias.
type Session struct{ token string }

// Token is called by users of the alias.
func (s *Session) Token() string { return s.token }

// Handle is the result of a public function.
type Handle struct{ open bool }

// Stats hangs on a method of Handle.
func (h *Handle) Stats() Stats { return Stats{} }

// Stats is what Handle.Stats gives.
type Stats struct{ n int }

// Count is called on the result of the result.
func (s Stats) Count() int { return s.n }

// Hidden is handed out by nothing.
type Hidden struct{}

// Get is part of an unused type.
func (Hidden) Get() int { return 1 }
