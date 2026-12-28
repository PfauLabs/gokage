package facts

// Slip is a line that looks like a copy of its neighbour with one name left as it was, such as the
// condition in `if in.Height != nil { out.Height = *in.Width }`.
type Slip struct {
	Kind SlipKind
	From Key
	Pos  Pos
	// Right is the neighbour that has the same value in its place.
	Right Pos
	// Target is the name of the flag, of the field with the tag or of the value that the condition asks
	// for. Have is what stands there, and Want the one with the name of the target.
	Target, Have, Want string
	// Explained: a comment stands there.
	Explained bool
}

// SlipKind says where a Slip stands.
type SlipKind int8

// The kinds of slips.
const (
	SlipFlag  SlipKind = iota // StringVar(&o.host, "port", ...)
	SlipTag                   // Port int `env:"HOST"` beside Host string `env:"HOST"`
	SlipGuard                 // if in.Height != nil { out.Height = *in.Width }
)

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
	// Fallback: the code has tried to decode the same data into something else before, or a comment
	// says that it takes what it finds.
	Fallback bool
	// Open: the code does something else with the map than to read constant keys, such as to
	// range over it, change it or keep it.
	Open bool
	// Into lists the functions of the workspace that get the map, or one inside of it, as an argument.
	Into []MapArg
}

// OpenKey is a key of an OpenMap, which the code may use several times. A comparison of its value alone
// does not count.
type OpenKey struct {
	// Path leads through nested maps as in "a.b". The elements of a list are at "a[]".
	Path string
	// Type is what the code asserts, empty if that is more than one type or none: the value goes
	// into a type switch or to other code as it is, or the code asks whether the key is there.
	Type string
}

// MapArg is the place of an argument. Path leads to the map inside of the followed one.
type MapArg struct {
	Path  string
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
	Pos         Pos
}

// Reference is a name in a comment that neither the package nor what it imports has.
type Reference struct {
	Pos Pos
	// Text is the name as written, Name the part of it that is missing.
	Text, Name string
	// Package is the name of the package that should have it, Owner the type.
	Package, Owner string
	// Documents is the declaration whose comment begins with the name.
	Documents string
}
