package facts

// Swap is a call in which two arguments have the names of each other's parameters.
type Swap struct {
	From Key
	// Callee names the function as in Foreign, and Func is its key if the workspace declares it.
	Callee string
	Func   Key
	Pos    Pos
	// First and Second are the arguments as written, Params the names of their parameters.
	First, Second string
	Params        [2]string
	// Type of both parameters.
	Type string
	// Return: the same function also has the call with the two names in the right order, so this
	// one is the way back.
	Return bool
	// Explained: a comment at the call speaks of an exchange.
	Explained bool
}

// OpenMap is a variable of type map[string]any, or a slice of such maps, as one function uses it.
type OpenMap struct {
	Func Key
	// Param is the number of the parameter, -1 for other variables.
	Param int32
	// Var is the variable if it belongs to a package of the workspace, None for a local one.
	Var  Key
	Pos  Pos
	Name string
	// Decoder names the function outside the workspace that got the address of the variable.
	Decoder string
	// Keys are the constant keys whose value the code uses.
	Keys []OpenKey
	// Open: the code does something else with the map than to read constant keys, such as to
	// range over it, change it or keep it.
	Open bool
	// Into lists the functions of the workspace that get the map as an argument.
	Into []MapArg
}

// OpenKey is a key of an OpenMap. The code may use it several times, but not for the presence
// of the key alone.
type OpenKey struct {
	// Path leads through nested maps as in "a.b". The elements of a list are at "a[]".
	Path string
	// Type is what the code asserts, empty if that is more than one type or none: the value goes
	// into a type switch or to other code as it is.
	Type string
}

// MapArg is the place of an argument.
type MapArg struct {
	Func  Key
	Param int32
}

// ChannelUse is one use of a field or package variable that holds a channel.
type ChannelUse struct {
	Var Key
	How ChannelHow
	Pos Pos
}

// ChannelHow is what the code does with a channel.
type ChannelHow uint8

// ChannelElsewhere: it goes to other code or into another variable, or comes from there.
const (
	ChannelMake ChannelHow = iota + 1
	ChannelReceive
	ChannelSend
	ChannelClose
	ChannelElsewhere
)

// Registered is one use of a field or package variable with a metric or a command, which does nothing
// until the code adds it somewhere.
type Registered struct {
	Var Key
	How RegisteredHow
	Pos Pos
}

// RegisteredHow is what the code does with such a value.
type RegisteredHow uint8

// Elsewhere: it goes to other code, which may add it, or comes from there.
const (
	Made RegisteredHow = iota + 1
	Used
	Elsewhere
)

// ContextKey is the key in `context.WithValue(ctx, key, value)` or `ctx.Value(key)`.
type ContextKey struct {
	// ID is the same for equal keys, and empty when the code computes the key.
	ID string
	// Type is the type of the key, Named the constant or variable that holds it.
	Type, Named Key
	Set         bool
	// Func: the code expects a function, as a test gives it to replace one of the program.
	Func bool
	Pos  Pos
}
