package facts

// Param is a parameter of a function.
type Param struct {
	// Name is "" or "_" when the code of the function cannot use it.
	Name string
	// Type is the type with full package paths, "...T" for the last one of a variadic function.
	Type string
	// Into names the functions outside the workspace that get the parameter, if it is an
	// interface.
	Into []string
	// Checked: the code compares the parameter, or its length, with a constant.
	Checked bool
}

// ValueKind says what an argument is.
type ValueKind uint8

const (
	// OtherValue: something that depends on more than the call.
	OtherValue ValueKind = iota
	// Literal: the call writes the value itself, and Text is that code.
	Literal
	// Constant: Text is the value of a constant with a name, or of a variable that has only one.
	Constant
	// ZeroValue: nil, or T{} without anything in it. Text is "nil" for the first.
	ZeroValue
	// Named: Text is the name of a function or a package variable.
	Named
	// Forwarded: parameter Param of the function around the call.
	Forwarded
)

// Value is what a call of a function of the project passes for a parameter. A site has none for
// arguments that nothing is known about.
type Value struct {
	// Index is the place among the parameters, the receiver not counted.
	Index int32
	Kind  ValueKind
	Param int32
	Text  string
	// Type is the concrete type of a value that becomes an interface for the call.
	Type string
}

// Narrowing is a value of an interface of the project that becomes another interface.
type Narrowing struct {
	Iface Key
	// Methods are those that the other interface asks for.
	Methods []Signature
}

// Forward is a function whose body does nothing but call another function with the same
// parameters, in their order, and return what that one returns.
type Forward struct {
	Func Key
	// Callee is the other function, named as in Package.Foreign or by its key.
	Callee string
	// Target is the other function when the project declares it.
	Target Key
	// Named: the comment of the function names the other one or says that it delegates.
	Named bool
}
