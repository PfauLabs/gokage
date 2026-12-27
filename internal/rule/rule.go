// Package rule holds the one table of gokage's rules. The help text, the JSON and SARIF
// output and the links to the documentation are made from it.
package rule

import (
	"fmt"
	"strings"
)

const docsBase = "https://github.com/PfauLabs/gokage/blob/main/docs/rules/"

// Severity is how a finding is shown.
type Severity string

const (
	Error   Severity = "error"
	Warning Severity = "warning"
)

// Profile groups rules by how far their findings can be trusted.
type Profile string

const (
	// Slop holds the precise rules; their findings are errors.
	Slop Profile = "slop"
	// Architecture holds rules of taste that good code breaks at times.
	Architecture Profile = "architecture"
	// Experimental holds rules whose precision is not measured yet. They run only on request.
	Experimental Profile = "experimental"
)

// Profiles lists every profile.
var Profiles = []Profile{Slop, Architecture, Experimental}

// Severity of the findings of the profile's rules.
func (p Profile) Severity() Severity {
	if p == Slop {
		return Error
	}
	return Warning
}

// Rule describes one rule.
type Rule struct {
	Name     string
	Profile  Profile
	Category string
	// Summary says what the rule catches, in one sentence.
	Summary string
	// Help says what to do about any finding of the rule.
	Help string
	// Fixable rules have findings that `gokage fix` can repair.
	Fixable bool
}

// Docs is the address of the rule's page.
func (r *Rule) Docs() string { return docsBase + r.Name + ".md" }

// Suppression is the comment that silences a finding, with the reason left to fill in.
func (r *Rule) Suppression() string { return fmt.Sprintf("//gokage:ignore %s <reason>", r.Name) }

const (
	errorDiscipline = "Error discipline"
	hollowLayers    = "Dead & hollow layers"
	copies          = "Copies"
	abstractions    = "Needless abstractions"
	untypedData     = "Untyped data"
	calls           = "Calls"
	hollowTests     = "Hollow tests"
)

// The rules, by name.
var (
	UnwiredCode = &Rule{
		Name: "unwired-code", Profile: Slop, Category: hollowLayers, Fixable: true,
		Summary: "Production code that nothing reaches, or only tests do.",
		Help:    "delete the code with the tests that only exercise it, or call it from production code",
	}
	SingleImplInterface = &Rule{
		Name: "single-impl-interface", Profile: Experimental, Category: hollowLayers,
		Summary: "Internal interfaces with one implementation and no test double.",
		Help:    "use the implementing type directly and delete the interface",
	}
	InertConfigField = &Rule{
		Name: "inert-config-field", Profile: Architecture, Category: hollowLayers,
		Summary: "Settings and flags that the program accepts and nothing reads.",
		Help:    "read the setting where it should take effect, or delete it with its documentation",
	}
	PhantomSetting = &Rule{
		Name: "phantom-setting", Profile: Experimental, Category: hollowLayers,
		Summary: "Flags in the documentation and variables in examples of an environment that no code knows.",
		Help:    "correct the text, or add the setting that it promises",
	}
	SilentError = &Rule{
		Name: "silent-error", Profile: Architecture, Category: errorDiscipline,
		Summary: "Errors that are lost where the code does not show it, so that a result is wrong or data is gone.",
		Help:    "return the error, handle it, or say in a comment why it does not matter",
	}
	DroppedError = &Rule{
		Name: "dropped-error", Profile: Experimental, Category: errorDiscipline,
		Summary: "Errors that the code drops with `_ =` or `return nil` where it may matter.",
		Help:    "return the error, handle it, or say in a comment why it does not matter",
	}
	FalseSuccess = &Rule{
		Name: "false-success", Profile: Experimental, Category: errorDiscipline,
		Summary: "Code that drops the error of a write and then says that it has worked.",
		Help:    "report the error, and say that it has worked only if it has",
	}
	ErrorSourceErasure = &Rule{
		Name: "error-source-erasure", Profile: Experimental, Category: errorDiscipline,
		Summary: "Errors that are turned into text before the code that asks for them with errors.Is or errors.As, and questions for errors that nothing returns.",
		Help:    "wrap the error with `%w` instead of printing it into another",
	}
	StringlyMatchedError = &Rule{
		Name: "stringly-matched-error", Profile: Architecture, Category: errorDiscipline,
		Summary: "Code that tells the project's own errors apart by their text.",
		Help:    "give the error a variable or a type, and ask with errors.Is or errors.As",
	}
	LogAndReturn = &Rule{
		Name: "log-and-return", Profile: Architecture, Category: errorDiscipline,
		Summary: "Errors that a function logs and returns, and a caller logs again.",
		Help:    "return the error with its context and log it once, where it is handled",
	}
	InvariantArgument = &Rule{
		Name: "invariant-argument", Profile: Architecture, Category: abstractions,
		Summary: "Parameters that every call leaves empty or sets to the same bool.",
		Help:    "delete the parameter and the code that only another value reaches",
	}
	UnsetField = &Rule{
		Name: "unset-field", Profile: Architecture, Category: hollowLayers,
		Summary: "Struct fields that the code reads and that nothing ever sets.",
		Help:    "set the field where the struct is made, or delete it with the code that depends on it",
	}
	UnusedInterfaceMethod = &Rule{
		Name: "unused-interface-method", Profile: Architecture, Category: abstractions,
		Summary: "Methods of interfaces that nobody calls through the interface.",
		Help:    "delete the method from the interface, and from the types where nothing else uses it",
	}
	WriteOnlyField = &Rule{
		Name: "write-only-field", Profile: Architecture, Category: hollowLayers,
		Summary: "Struct fields that the code sets and never reads, or never uses.",
		Help:    "delete the field and the code that sets it, or read it where its value matters",
	}
	UnproducedVariant = &Rule{
		Name: "unproduced-variant", Profile: Architecture, Category: hollowLayers,
		Summary: "Constants that the code checks for and that nothing ever produces.",
		Help:    "delete the constant with the branches that handle it, or use it where the case arises",
	}
	ForwardingWrapper = &Rule{
		Name: "forwarding-wrapper", Profile: Architecture, Category: abstractions,
		Summary: "Unexported functions that only call another function with the same parameters.",
		Help:    "call the other function directly and delete the wrapper",
	}
	AssertlessTest = &Rule{
		Name: "assertless-test", Profile: Architecture, Category: hollowTests,
		Summary: "Tests that can only fail by panicking.",
		Help:    "compare the result with what it should be, or delete the test",
	}
	MockOnlyTest = &Rule{
		Name: "mock-only-test", Profile: Architecture, Category: hollowTests,
		Summary: "Tests that never reach production code of the project.",
		Help:    "call the production code that the test is about, or delete the test",
	}
	DuplicateBody = &Rule{
		Name: "duplicate-body", Profile: Architecture, Category: copies,
		Summary: "Functions with the same signature and body.",
		Help:    "keep one copy where all callers can reach it and delete the others",
	}
	RepeatedLogic = &Rule{
		Name: "repeated-logic", Profile: Architecture, Category: copies,
		Summary: "Functions that differ in a few places, and blocks of code that several functions repeat.",
		Help:    "keep the code once, in a function that takes what differs as parameters",
	}
	IncompleteCopy = &Rule{
		Name: "incomplete-copy", Profile: Experimental, Category: copies,
		Summary: "Functions that copy or compare a struct field by field and leave one out.",
		Help:    "handle the field as well, or say in a comment why it is left out",
	}
	UncheckedStatus = &Rule{
		Name: "unchecked-status", Profile: Architecture, Category: errorDiscipline,
		Summary: "HTTP answers that the code saves or decodes without a look at the status.",
		Help:    "return an error if the status is not the expected one, before the body is used",
	}
	UnfedMetric = &Rule{
		Name: "unfed-metric", Profile: Architecture, Category: hollowLayers,
		Summary: "Metrics that the code registers and never updates.",
		Help:    "update the metric where the thing happens, or delete it",
	}
	OneSidedContextKey = &Rule{
		Name: "one-sided-context-key", Profile: Experimental, Category: hollowLayers,
		Summary: "Values that the code asks a context for and nothing puts there, and values that it puts there and nothing asks for.",
		Help:    "put the value into the context, or delete the side that is left",
	}
	NeverRegistered = &Rule{
		Name: "never-registered", Profile: Experimental, Category: hollowLayers,
		Summary: "Prometheus metrics that the code updates and never registers, and cobra commands that it sets up and never adds.",
		Help:    "register the metric or add the command, or delete it",
	}
	DeadChannel = &Rule{
		Name: "dead-channel", Profile: Architecture, Category: hollowLayers,
		Summary: "Channels that the code waits for and nothing sends on or closes, and channels that nothing receives from.",
		Help:    "close the channel or send on it where the thing happens, or delete it with the code that waits",
	}
	AnswersTwice = &Rule{
		Name: "answers-twice", Profile: Architecture, Category: errorDiscipline,
		Summary: "HTTP handlers that go on after they have answered with a failure.",
		Help:    "return after the answer",
	}
	StdlibReimplementation = &Rule{
		Name: "stdlib-reimplementation", Profile: Architecture, Category: copies,
		Summary: "Helper functions that do what a function of the standard library does.",
		Help:    "call the standard library instead of the helper, or in it",
	}
	UntypedJSON = &Rule{
		Name: "untyped-json", Profile: Architecture, Category: untypedData,
		Summary: "Decoded data in a map[string]any that the code reads by three or more fixed keys.",
		Help:    "decode into a struct with a field for each key",
	}
	SwappedArguments = &Rule{
		Name: "swapped-arguments", Profile: Experimental, Category: calls,
		Summary: "Two values of one type in each other's place, going by the names of arguments, fields and results.",
		Help:    "put the two in each other's place",
	}
	PrintedPointer = &Rule{
		Name: "printed-pointer", Profile: Architecture, Category: calls,
		Summary: "Pointers to a number, a text or a bool that are printed as an address.",
		Help:    "print the value that the pointer points to",
	}
)

// All lists every rule in report order.
var All = []*Rule{SilentError, FalseSuccess, DroppedError, ErrorSourceErasure, StringlyMatchedError, LogAndReturn, UncheckedStatus, AnswersTwice,
	UnwiredCode, SingleImplInterface, InertConfigField, PhantomSetting, WriteOnlyField, UnsetField, IncompleteCopy, UnfedMetric, NeverRegistered, OneSidedContextKey, DeadChannel, UnproducedVariant,
	UnusedInterfaceMethod, InvariantArgument, ForwardingWrapper, DuplicateBody, RepeatedLogic, StdlibReimplementation, SwappedArguments, PrintedPointer, UntypedJSON,
	AssertlessTest, MockOnlyTest}

// ByName finds a rule.
func ByName(name string) (*Rule, error) {
	for _, r := range All {
		if r.Name == name {
			return r, nil
		}
	}
	names := make([]string, len(All))
	for i, r := range All {
		names[i] = r.Name
	}
	return nil, fmt.Errorf("unknown rule `%s` (known rules: %s)", name, strings.Join(names, ", "))
}
