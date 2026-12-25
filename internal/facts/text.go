package facts

// Text is code in one line, without the names that only its author sees. The parameters of the
// function are p0, p1 and so on, its receiver is r, and the variables that the code makes are
// v0, v1 in the order they appear. Everything else has its full name. Only < and <= are used,
// and the sides of == and != have an order: literals come first, then what is an Operand, then
// what the code computes, and within these the smaller text.
type Text struct {
	// Code is empty if the code has something in it that no short helper has.
	Code string
	// Gives lists the types of the results, each with a comma behind it. A slice or map with a
	// name goes by the type behind the name, here and in the code.
	Gives string
	// Values are the expressions in Code that use no variable made by the code.
	Values []Operand
}

// Operand is an expression that could be an argument of a call.
type Operand struct {
	// Text is the expression as it stands in Text.Code, and Code as it stands in the source.
	Text, Code string
	// Type is the full type, for a named slice or map the type behind the name.
	Type string
	// Works: the expression calls a function that may do more than compute.
	Works bool
	// Through are the pointers that the expression reads through, as they stand in Text.Code.
	// Where one of them is nil, the expression panics.
	Through []string
}

// KeyList is a variable in the middle of a function that gets its content from one loop, and
// is then given to a function such as sort.Strings.
type KeyList struct {
	Func Key
	Name string
	Pos  Pos
	// Text is the code from the declaration to the call. Its last statement returns the
	// variable, so that it reads like a helper.
	Text Text
}
