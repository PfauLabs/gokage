// Package facts defines what the extraction writes down about a package and what the rules
// read. Nothing here, or in any package that works on facts, knows about go/types.
package facts

// Version is part of every cache key. Raise it whenever the meaning of a fact changes.
const Version = 109

// Prometheus is the package of the metrics that Package.Fed is about, and Metrics are their types.
const Prometheus = "github.com/prometheus/client_golang/prometheus"

var Metrics = []string{"Counter", "Gauge", "Histogram", "Summary", "CounterVec", "GaugeVec", "HistogramVec", "SummaryVec"}

// Cobra is the package of the commands that Package.Registered is about.
const Cobra = "github.com/spf13/cobra"

// Key is an index into Package.Keys, or None.
type Key int32

// None stands for "no symbol": code that runs when the package is initialized, or a target
// outside the workspace.
const None Key = -1

// Package holds the facts of one package with its in-package tests, or of one external
// test package.
type Package struct {
	// Path is the import path; an external test package ends in "_test".
	Path   string
	Name   string
	Module string
	// ForTests: the package comment says that only tests use the package.
	ForTests bool
	// Imports lists the packages that production files import, TestImports those that only
	// tests import. Paths are resolved: vendored packages have their real names.
	Imports, TestImports []string

	// Keys are the symbols that the facts below name, such as "example.com/m/p.T.Method".
	Keys []string

	Files       []File
	Decls       []Decl
	Refs        []Ref
	Types       []Type
	Interfaces  []Interface
	Conversions []Conversion
	Bodies      []Body
	// Atoms holds the names, literals and types in the statements of Bodies. The names of
	// functions, types and fields start with "func ", "type " and "field ", and with "key "
	// where a literal sets a field. Shapes holds hashes of what statements look like without
	// them.
	Atoms  []string
	Shapes []uint64
	Drops  []Drop
	// Answers is about production code.
	Answers   []Answer
	Fieldwise []Fieldwise
	// Fed lists the metrics that production code does more with than to register them.
	Fed []Key
	// Channels tells what the code does with the channels in fields and package variables.
	Channels []ChannelUse
	// Registered tells what the code does with the metrics and commands in fields and package variables.
	Registered []Registered
	// ContextKeys lists the keys with which the code puts values into a context or asks for them.
	ContextKeys []ContextKey
	// AsksStatus lists the functions that look at the status of an HTTP response.
	AsksStatus []Key
	Responses  []Response
	// Swaps and OpenMaps are about production files, as Bodies and Drops are, so Merge has
	// nothing to move.
	Swaps    []Swap
	Shown    []Shown
	Relays   []Relay
	KeyLists []KeyList
	OpenMaps []OpenMap
	// Foreign names the functions outside the workspace that Calls refer to, such as
	// "os.WriteFile" and "(*os.File).Close".
	Foreign []string
	Calls   []ForeignCall
	// Procs, Sites and Flows are the material for the call graph.
	Procs []Proc
	Sites []Site
	Flows []Flow
	// Slots names places that hold function values: "param f 0", "result f 0", "field T.F",
	// "var v". The same place has the same name in every package.
	Slots  []string
	Errors Errors
	Tests  []Test
	// Names holds identifiers in string literals that look like templates, and the targets of
	// //go:linkname: users of our code that the references miss.
	Names []string
	// Linked lists the targets of //go:linkname in full, written like Keys.
	Linked []string
	// Assigned holds the keys that string literals of production code give a value, as in
	// "retries = %d\n": the code writes a file with them.
	Assigned []string
	// Picked holds the keys that production code takes out of decoded data without a type that has
	// a name: retries for `options["retries"]` of a map with values of any type, and toml:retries for
	// a field with this tag that it reads from a struct written inside a function.
	Picked []string
	// Asked holds the methods of each interface that the code writes in place or inside a
	// function, as in `v.(interface{ Flush() })`.
	Asked      [][]Signature
	Narrowings []Narrowing
	// NameUses and Mentions are about production files: uses of a library by a name, and the other
	// constants that could be a name.
	NameUses []NameUse
	Mentions []Mention
	// WholeMaps lists package variables with a map that production code uses other than to look
	// up one key.
	WholeMaps []Key
	// Opened names the interfaces whose values become values of type any, and with that may be
	// printed or encoded.
	Opened   []string
	Forwards []Forward
	// Made lists types without fields whose values come from other values: a conversion of
	// something that is no constant, arithmetic, counting.
	Made []Key
	// Blanks are declarations that only keep the compiler quiet: `var _ I = T{}`.
	Blanks []BlankVar
	// Compared lists types whose whole value is read: compared with == or used as a map key.
	// TestCompared lists those that test files compare.
	Compared, TestCompared []Key
}

// File is one Go file.
type File struct {
	// Path is relative to the root of the module or workspace, with forward slashes.
	Path      string
	Test      bool
	Generated bool
	// Constrained: only some build configurations include the file, by its name or a
	// //go:build line.
	Constrained bool
	// Copied: a comment or a license beside it says that the code comes from another project,
	// where changes belong.
	Copied bool
	// Go is the version of the language that the file is written in, as "go1.21".
	Go       string
	Comments []Comment
}

// Comment is a comment that addresses gokage, or looks like it was meant to.
type Comment struct {
	Line, Column int
	Text         string
	// Alone: no code stands before the comment on its line.
	Alone bool
	// From and To are the lines that a comment alone on its line speaks for: a whole declaration
	// when it belongs to a doc comment, else the next line of code, or the line after the last one.
	From, To int
}

// BlankVar is a variable declaration without a name and without effect.
type BlankVar struct {
	File, Line int32
	Uses       []Key
	// Type is the type of the value, and Methods what the declared interface asks of it.
	Type             Key
	Methods          []string
	CutStart, CutEnd int
}

// Kind of a declaration.
type Kind uint8

const (
	Func Kind = iota + 1
	Method
	TypeName
	InterfaceMethod
	Field
	Const
	Var
)

// Decl is a package-level declaration, a method, a field or a method of an interface.
type Decl struct {
	Key    Key
	Kind   Kind
	Name   string
	Parent Key
	Pos    Pos
	// FromLine and ToLine are the lines of the whole declaration.
	FromLine, ToLine int
	// CutStart and CutEnd are the bytes to delete to remove the declaration with its comments;
	// both zero when it cannot go alone.
	CutStart, CutEnd int
	// Group is the line of the parenthesized declaration that holds this one and others, else 0.
	Group int
	// Type is the signature or type with full package paths.
	Type string
	Tag  string
	// Alias marks `type T = other.T`, Generic a type with type parameters.
	Alias, Generic bool
	// Exposes lists the workspace types that whoever can use the declaration gets hold of:
	// results and parameters, exported fields, what an alias stands for.
	Exposes []Key
	// Params are the parameters of a function without the receiver.
	Params []Param
	// Same is the constant that a constant only gives another name.
	Same Key
	// Zero marks constants that are the zero value of their type.
	Zero bool
	// Embedded marks an embedded field.
	Embedded bool
	// Bound marks code that is reached by name from outside Go: //export, //go:linkname, or a
	// function without a body.
	Bound bool
	// Runs: building the value of the variable does something that must not go with it.
	Runs bool
	// TakesTest marks functions with a parameter such as *testing.T: helpers for tests.
	TakesTest bool
	// Kept: a comment at the declaration says that it is for tests, or keeps another linter
	// from calling it unused. At a field: a comment says that it is deprecated.
	Kept bool
	// Partial: the comment of the type says that the code does not use all of it, or that it
	// describes the data of another program.
	Partial bool
	// Planned: the comment of the type speaks of an implementation that is still to come.
	Planned bool
	// Unused: the comment knows that nothing uses the declaration.
	Unused bool
}

// Pos is a place in Files[File]. Columns count characters from 1. End is exclusive.
type Pos struct {
	File                             int32
	Line, Column, EndLine, EndColumn int32
}

// Access says how a reference uses its target.
type Access uint8

const (
	Read Access = iota
	Write
	Call
	// Address: &x.F or a method call that needs the address.
	Address
	// InType: named in a type, a signature or a conversion.
	InType
	// Tested: the type in `x.(T)` or in a case of a type switch.
	Tested
	// Compared: a constant beside == or another comparison, or in a case of a switch.
	Compared
	// Assertion: the target occurs only in `var _ I = T`, which uses nothing.
	Assertion
	// Ordered: a constant beside < or another comparison that asks for more or less.
	Ordered
	// Listed: a constant with others where code only says yes or no to them, as in
	// `case A, B: return true` or `return x == A || x == B`.
	Listed
)

// Ref is a use of a symbol of the workspace.
type Ref struct {
	// From is the declaration the use is written in, None for package initialization.
	From, To Key
	Access   Access
	File     int32
	Line     int32
	Column   int32
	// Runs marks uses in the initializer of a package variable that does more than build a
	// value: they happen even if nobody reads the variable.
	Runs bool
	// Element: the write goes into a map or slice that the target holds, which other code may
	// hold too.
	Element bool
	// Fixed: the write gives a value that is the same each time, such as a default.
	Fixed bool
	// Into names the function outside the workspace that gets the address, such as
	// "flag.StringVar", or the field of a literal, such as
	// "github.com/urfave/cli/v2.StringFlag.Destination".
	Into string
	// For is the field that a read serves, and nothing else: the one that gets a copy in
	// `b.y = a.x` and in `B{y: a.x}`, the same one in `a.x = trim(a.x)` and in
	// `if a.x == 0 { a.x = 5 }`.
	For Key
}

// Type is a named type that is not an interface.
type Type struct {
	Key Key
	// Methods is the method set of the pointer type, promoted methods included.
	Methods []Signature
	// Reach lists workspace types found directly in the type: fields, elements, pointers.
	Reach []Key
	// Holds lists those of them that no pointer or channel stands before.
	Holds []Key
	// Answers names the methods that an interface of a library asks for, when the type embeds another
	// type of that library: a struct with ent.Schema in it is there for ent to call.
	Answers []string
}

// Interface is a named interface type.
type Interface struct {
	Key     Key
	Methods []Signature
	// Constraint marks interfaces that list types, which only type parameters can use.
	Constraint bool
	// Embeds lists the workspace interfaces it embeds.
	Embeds []Key
}

// Signature is a method: its name and its type without the receiver.
type Signature struct {
	Name string
	Type string
	// Params and Results count its parameters and results.
	Params, Results int
	// Decl is where a workspace declares it.
	Decl Key
}

// Conversion is a concrete type that becomes an interface value or a type argument.
type Conversion struct {
	// From is the function it happens in.
	From Key
	// Type is a workspace type found in the converted value: T, *T, []T, map[K]T. It is None
	// when a foreign type becomes an interface of the workspace.
	Type Key
	// Direct: the value is T or *T itself, so its methods can be called through the interface.
	Direct bool
	// Pointer: the value is *T.
	Pointer bool
	// Behind: the value has T only behind a pointer or a channel, as *T, []*T or *[]T do.
	Behind bool
	// Interface is the target when a workspace declares it, else None.
	Interface Key
	// Foreign names the target when it is declared elsewhere, such as "net/http.Handler".
	Foreign string
	// Empty: the interface has no methods, so what is in the value takes reflection or an
	// assertion to see.
	Empty bool
	// TypeArg: the type is a type argument, and no value was seen.
	TypeArg bool
	// Into names the function outside the workspace that receives the value as an argument, or
	// the generic function or type that gets the type argument.
	Into string
	// Taker is the function of the workspace that receives it instead, as argument Param.
	Taker Key
	Param int32
	File  int32
}

// Body is the normalized code of a function.
type Body struct {
	Func Key
	// Hash is equal for bodies that do the same up to the names of locals.
	Hash string
	// Size counts expressions and statements; Logic those that call, compute or branch, and
	// Branches only the last.
	Size, Logic, Branches int
	// OneLine: the body is a single return or call of a few lines.
	OneLine bool
	// NilResults are the places of results that some return statement gives as nil together
	// with an error.
	NilResults []int32
	// Safe lists arguments with which the function gives a nil error, whatever else happens.
	Safe []SafeArg
	// Twin: a comment says that the function repeats another one on purpose.
	Twin bool
	// Text is the code of a short function in one line.
	Text Text
	// Doc is the doc comment of a function of a few lines.
	Doc string
	// Stmts are the statements of all but the smallest bodies, each before those inside it.
	Stmts []Stmt
	// Leaves holds the names and literals in the order of Stmts: an index of Package.Atoms,
	// or -1-i for Locals[i].
	Leaves []int32
	// Locals are the receiver, the parameters, the named results and the variables, in the
	// order they appear. The first Params of them come from the signature.
	Locals []Local
	Params int32
}

// Local is a variable of a function. Name and Type index Package.Atoms.
type Local struct{ Name, Type int32 }

// Stmt is a statement in a list of statements, or a case of a switch or select.
type Stmt struct {
	// Shape indexes Package.Shapes. Statements of one shape differ in names and literals only,
	// and have equally many statements inside.
	Shape int32
	// First: the statement begins a list.
	First bool
	// Inner counts the statements inside, on all levels. They come next.
	Inner int32
	// Leaves counts the names and literals outside of the inner statements.
	Leaves int32
	// Exit is what the statement does to those around it, and Ends one more than the index of
	// the one that it ends or that waits for it, zero for the function or a place that a label
	// names.
	Exit Exit
	Ends int32
	// Sets lists the variables that exist before the statement and get a new value from it.
	Sets []int32
	// Size is that of Body for this statement without the inner ones.
	Size int32
	// Line, Column and EndColumn are the place of the first line, ToLine is the last one.
	Line, Column, EndColumn, ToLine int32
}

// Exit says how a statement reaches out of the block it is in.
type Exit uint8

const (
	Stays Exit = iota
	Returns
	// Jumps: break, continue or goto.
	Jumps
	// Defers: the call runs when the function ends.
	Defers
)

// ForeignCall is a call of a function outside the workspace.
type ForeignCall struct {
	From Key
	// Callee is an index into Package.Foreign.
	Callee       int32
	File         int32
	Line, Column int32
}

// Shown is a pointer to a number, a text or a bool among the variadic arguments of a call whose
// format, if there is one, does not ask for the address.
type Shown struct {
	From Key
	// Pos and Code are those of the argument, and Type is what it points to.
	Pos  Pos
	Code string
	Type string
	// Callee is the full name of the called function, and Func its key if the project declares it.
	Callee string
	Func   Key
	// Explained: a comment stands at the call.
	Explained bool
}

// Relay is a function that hands its variadic parameter on, as in `log.Printf(format, args...)`.
type Relay struct {
	From   Key
	Callee string
	Func   Key
}

// DropKind says how an error is lost.
type DropKind uint8

const (
	// Blank: `_ = f()`. The code says that it does not care.
	Blank DropKind = iota + 1
	// Partial: `v, _ := f()`. The code goes on with v, whatever it is.
	Partial
	// Ignored: `if err != nil` whose body returns a nil error.
	Ignored
	// Skipped: `if err != nil {}`.
	Skipped
	// Unchecked: `f()` as a statement, with defer too.
	Unchecked
	// Unasked: `for rows.Next()` in a function that never calls rows.Err. Callee is Err, and
	// NilUsed the variable.
	Unasked
	// Unflushed: `w.Flush()` of a csv.Writer in a function that never calls w.Error. Callee is
	// Error, and NilUsed the variable.
	Unflushed
	// Spawned: `go f()`.
	Spawned
	// Deferred: `err = f()` in a deferred literal, where err is no result of the function around
	// it, so that nobody reads it any more. NilUsed is the variable.
	Deferred
	// Early: `defer f(err)` before err gets its value. NilUsed is the variable.
	Early
	// Unread: `db.Delete(&user)` as a statement, when the result holds the error.
	Unread
	// Replaced: `if err != nil { return tx.Rollback() }`. NilUsed is the variable.
	Replaced
	// Stale: a branch returns an error variable that is nil there. Code is the condition, and
	// NilUsed the variable.
	Stale
	// Once: `o.Do(func() { err = f() })` where the function around it returns err, which is NilUsed.
	// Code is `o.Do`.
	Once
)

// SafeArg is a constant for a parameter, the receiver not counted: the function begins with
// `if p == Value { ... return nil }`, and nothing can fail before that.
type SafeArg struct {
	Param int32
	Value string
}

// Fieldwise is a function that handles the fields of a struct one by one, all but a few.
type Fieldwise struct {
	Func, Type Key
	Pos        Pos
	// Compares: it is about equality. Otherwise it makes a copy.
	Compares bool
	Missing  []Key
	Named    int32
}

// Response is an HTTP response whose body the code uses without a look at the status.
type Response struct {
	From Key
	// Callee is the full name of the function that gives the response, and Func its key if the
	// project declares it.
	Callee string
	Func   Key
	// Saved: the body goes to a file. Otherwise the function decodes it and returns the value.
	Saved bool
	// Mute: the function has no error to return, and gives the same for every failure.
	Mute bool
	// Pos is the call that gives the response, Use and Code the one that uses the body.
	Pos, Use  Pos
	Code      string
	Explained bool
}

// Answer is a call at the end of a branch of an HTTP handler that gets the writer, when the code
// after the branch gives the writer to another call.
type Answer struct {
	From Key
	Pos  Pos
	Code string
	// First is the call in the branch, Second the one after it, by their full names.
	First, Second CalledBy
	// Failure: one of the arguments of the first call is an HTTP status from 400 on.
	Failure   bool
	Explained bool
}

// CalledBy names a function, with its key if the project declares it.
type CalledBy struct {
	Name string
	Func Key
}

// Drop is an error that production code throws away.
type Drop struct {
	Kind DropKind
	From Key
	Pos  Pos
	// Code is the statement on one line.
	Code string
	// Callee names the function the error comes from: a key of the workspace or
	// "os.WriteFile", "(*os.File).Close".
	Callee string
	// Func is the callee when the workspace declares it.
	Func Key
	// Explained: a comment at the statement says something.
	Explained bool
	// CanReturn: a function around the statement returns an error, so it could return this one.
	CanReturn bool
	// NilUsed is the variable that holds nil after the failure, when the code goes on to use
	// what it points to.
	NilUsed string
	// NilAt is the place of that variable among the results.
	NilAt int32
	// Answers: a constant or a struct is returned beside the nil error, as in `return false, nil`,
	// so somebody has chosen what the failure means.
	Answers bool
	// Checked: the code tests the result that came with the error, as in `if v != nil`.
	Checked bool
	// Leaving: the code runs because something else has failed.
	Leaving bool
	// Late: the code runs in a deferred literal, and nobody makes the same call before that.
	Late bool
	// Restores: the call puts back what was there before, as in `os.Rename(backup, path)`. In code
	// that leaves with an error, the place has been cleared just before.
	Restores bool
	// Kept: nothing is lost with the call, because the function also returns what it was to write,
	// or because the transaction has only read.
	Kept bool
	// Nearby: the same function returns the error of another call of the same function.
	Nearby bool
	// Searches: a loop looks for one thing, and the function has a plain answer if there is none.
	Searches bool
	// Tested: a condition asks for the variable that the call fills.
	Tested bool
	// Closed: the function looks at the error of the Close method of the value that a loop runs on.
	Closed bool
	// Told: the function says something when the call that gave the value of a loop fails.
	Told bool
	// Tells: another return of the same function gives an error.
	Tells bool
	// CheckedBefore: before the statement, the function leaves when another call has failed.
	CheckedBefore bool
	// Claims: the function returns a text that says "not found", whatever the failure was.
	Claims bool
	// Hands: the function returns something that the call has got.
	Hands bool
	// Fixed: the call takes texts, and none of them is Outer. For a function of the workspace: it has
	// arguments, and all of them are nil.
	Fixed bool
	// Outer: a text that the call gets may be anything: a parameter, a setting, or one that the
	// function has put together.
	Outer bool
	// Inside: the value of a loop is asked for its error or handed on, but only inside of the loop.
	Inside bool
	// Shadowed: a result of the function has the name of the variable, and is another one.
	Shadowed bool
	// Shown: a later call of the same function gets the same path or file and is checked.
	Shown bool
	// Zero: a value is returned beside the nil error, whatever it is.
	Zero bool
	// Announces is the text with which the code says right after a dropped error that all went well,
	// and AnnouncedAt the place of that statement.
	Announces   string
	AnnouncedAt Pos
	// Consts holds the constants among the arguments of a function of the workspace.
	Consts []SafeArg
}
