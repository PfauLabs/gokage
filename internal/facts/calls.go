package facts

// Proc is a function with a body, or a function literal inside one.
type Proc struct {
	// Func is the declared function that the code is written in, None for initializers.
	Func Key
	// Outer is the Proc around a function literal, -1 for a declared function.
	Outer int32
	File  int32
	// GivesUp: the code itself calls panic, or skips a test whatever happens.
	GivesUp bool
	// Endless: no way through the code comes to a return, because it panics or goes on forever.
	Endless bool
	// Tests: a parameter is a *testing.T or something else that makes a test fail, or the code
	// keeps one in a field.
	Tests bool
	// Unseen: the calls of the function are not known, because it is written in another language
	// or touches C.
	Unseen bool
}

// Site is a call.
type Site struct {
	Proc int32
	// Targets says what may be called.
	Targets []Target
	// Args lists function values among the arguments.
	Args []Argument
	// Values says what is known about the arguments of a function of the workspace.
	Values []Value
	// Loop: the call is inside a loop. TriesOn: the loop makes it again after it has returned an
	// error.
	Loop, TriesOn bool
	// Tests: an argument can make a test fail, such as a *testing.T.
	Tests        bool
	File         int32
	Line, Column int32
}

// Argument is a function value passed to a call.
type Argument struct {
	Index   int32
	Targets []Target
}

// Target is a function or the place a function value comes from. Exactly one field is set.
// Every field is one more than the index or key it stands for, so that zero means unset.
type Target struct {
	// Func is a declared function or method of the workspace.
	Func Key
	// Method is an interface method of the workspace: any implementation may run.
	Method Key
	// Proc is a function literal.
	Proc int32
	// Foreign indexes Package.Foreign.
	Foreign int32
	// Slot indexes Package.Slots.
	Slot int32
}

// Flow says that the function values of From may be stored in Slot.
type Flow struct {
	Slot int32
	From []Target
}
