package facts

// Failing are the methods that a test fails with.
var Failing = map[string]bool{"Error": true, "Errorf": true, "Fatal": true, "Fatalf": true, "Fail": true, "FailNow": true}

// Test is a function that `go test` runs as a test.
type Test struct {
	Func Key
	// Idle: it calls nothing, or skips itself whatever happens.
	Idle bool
	// ByHand: it runs only when somebody sets an environment variable or passes a flag.
	ByHand bool
	// Survives: its name, a comment or a text in it says that getting to the end is what counts,
	// as in "must not panic", or that only the compiler or the race detector checks something. It
	// stays false for a test that calls t.Error or the like itself.
	Survives bool
	// Waits: it starts goroutines, or waits for a channel or a group, so that a deadlock or a
	// race makes it fail.
	Waits bool
	// Compiles: it declares variables without a name, for the compiler to check their types.
	Compiles bool
}
