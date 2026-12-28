package facts

// Errors holds what production code does with errors: where they come from, where they go, and
// who looks at them. Test files have none of these facts.
type Errors struct {
	// Results says what functions return as their errors.
	Results []ErrorResult
	// Args lists the calls that get an error, or its text.
	Args []ErrorArg
	// Asks are the places that tell errors apart.
	Asks     []ErrorAsk
	Failures []Failure
	// Erasures are the places that keep only the text of an error.
	Erasures  []Erasure
	Sentinels []Sentinel
}

// OriginKind says what an Origin stands for.
type OriginKind uint8

const (
	// Unknown: a field, a channel, a call of a function that nothing is known about.
	Unknown OriginKind = iota + 1
	// NilError: a nil constant.
	NilError
	// Returned: result Result of the call Package.Sites[Index].
	Returned
	// Given: parameter Index of the function around it, the receiver not counted.
	Given
	// Variable: the value of a package variable, such as io.EOF.
	Variable
	// Typed: a value of a concrete type, made in place.
	Typed
	// Message: errors.New or fmt.Errorf.
	Message
	// Received: a string in a field, which may be the message of another process.
	Received
)

// Origin is one place that an error value may come from.
type Origin struct {
	Kind          OriginKind
	Index, Result int32
	// Name is the full name of the variable or type, such as "io.EOF".
	Name string
	// Text is the format of a Message, "" when it is not constant. Const is the full name of
	// the constant that holds it, "" when it is written in place.
	Text, Const string
	// Wrapped: the value holds this error, so that errors.Is and errors.As find it.
	Wrapped bool
	// Erased is one more than the index of the Erasure after which only the text is left.
	Erased       int32
	File         int32
	Line, Column int32
}

// Same tells whether two origins in one function are the same error, wrapped or not.
func (o Origin) Same(p Origin) bool {
	return o.Kind != Unknown && o.Kind == p.Kind && o.Index == p.Index && o.Result == p.Result && o.Name == p.Name &&
		o.File == p.File && o.Line == p.Line && o.Column == p.Column
}

// ErrorResult is an error result of one return statement. A nil that is returned because a
// parameter was nil is left out.
type ErrorResult struct {
	Proc int32
	// Index counts all results of the function, errors or not.
	Index int32
	From  []Origin
	// Not names the variables and types that the error cannot be here, because the code has asked
	// for them and has returned something else.
	Not []string
}

// ErrorArg is an argument that is an error, holds one, or shows its text.
type ErrorArg struct {
	// Site indexes Package.Sites.
	Site int32
	// Index is the place among the parameters, the receiver not counted.
	Index int32
	From  []Origin
	// Stderr: another argument is os.Stderr.
	Stderr bool
	// Begun is the call that has made the receiver of a chain, such as
	// "github.com/rs/zerolog/log.Warn" for `log.Warn().Str("id", id).Err(err)`.
	Begun string
	// Known: the call runs only after a question about the error had the answer yes, as in
	// `if errors.Is(err, ErrX)`.
	Known bool
}

// ErrorAsk is code that tells errors apart.
type ErrorAsk struct {
	Proc int32
	Pos  Pos
	// By is what asks: "errors.Is", "errors.As", "==", "a type assertion", or the function that
	// searches the text of the error, such as "strings.Contains".
	By string
	// Of is the error that the code looks at.
	Of []Origin
	// For holds the variables and types it looks for.
	For []Origin
	// Text is the constant that the text of the error is compared with. Fold: in any case.
	Text string
	Fold bool
	// With holds the other constants of the same condition: `a && b` asks for both.
	With []string
	// Const is the full name of the constant with the Text, "" when it is written in place.
	Const string
	// Explained: a comment at the search, or that of the function or the pattern, speaks of
	// texts or quotes this one, so that somebody has decided to look at it.
	Explained bool
	// Not names the variables and types that the error cannot be here, as in ErrorResult.
	Not []string
	// Deeper: the function calls Unwrap, and so looks at what is inside itself, or gives the error to another
	// one that answers with yes or no.
	Deeper bool
}

// Failure is `if err != nil` in a function that returns an error, when its branch gives the
// error to a call and returns it, wrapped or as text.
type Failure struct {
	Proc int32
	Pos  Pos
	From []Origin
	// Calls indexes Package.Sites: the calls in the branch that get the error.
	Calls []int32
	// Explained: a comment stands at the branch.
	Explained bool
	// Without: the message says that the code goes on without what failed.
	Without bool
}

// Erasure is a call that makes an error from the text of another.
type Erasure struct {
	Pos Pos
	// Call is the function as it is written, such as "fmt.Errorf".
	Call string
	// Verb is the "v" of %v, or "" for a function without a format.
	Verb string
}

// Sentinel is an error in a package variable.
type Sentinel struct {
	Var  Key
	From []Origin
}
