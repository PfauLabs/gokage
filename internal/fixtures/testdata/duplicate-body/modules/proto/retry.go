package proto

import "time"

// Retry is how long to wait before the next try.
func Retry(n int) time.Duration {
	wait := time.Duration(n*n) * 100 * time.Millisecond
	return min(wait, 30*time.Second)
}
