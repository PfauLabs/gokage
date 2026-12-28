// Package auth knows who may do what.
package auth

// PermissionRead is enough to look.
const PermissionRead = 1

// Allowed tells whether somebody may look, see [CheckRole] for more.
func Allowed(permission int) bool { return permission == PermissionRead }
