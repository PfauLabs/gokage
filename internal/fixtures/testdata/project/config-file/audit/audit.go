// Package audit is not under `[api] public`, so its exported names need a user.
package audit

import "errors"

var errOdd = errors.New("odd")

// Record matters, because the configuration says so.
func Record(n int) error {
	if n%2 == 1 {
		return errOdd
	}
	return nil
}

// Unused is reported.
func Unused() {}
