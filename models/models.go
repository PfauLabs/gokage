// Package models holds what gokage knows about libraries: which errors mean nothing, what
// fills a value from a file or from flags. The knowledge is data, so that projects can add
// their own in gokage.toml.
package models

import (
	"embed"
	"fmt"
	"io/fs"
	"reflect"
	"strings"

	"github.com/BurntSushi/toml"
)

//go:embed *.toml
var builtin embed.FS

// Models describes library functions. Functions are named as in "os.Remove",
// "(*bytes.Buffer).Write" and "(io.Closer).Close"; `*` stands for any text.
type Models struct {
	Errors struct {
		// Harmless functions return an error that callers may drop without a word.
		Harmless []string `toml:"harmless"`
		// Serious functions change something that lasts or that others see, so that even
		// `_ = f()` needs a reason.
		Serious []string `toml:"serious"`
		// Decoders read data in a format, and fail when it is damaged.
		Decoders []string `toml:"decoders"`
		// Ends lists the Err methods of values whose loop method gives false after a failure.
		Ends []string `toml:"ends"`
		// Holders return a value that holds the error, which is lost when nobody reads the value.
		Holders []string `toml:"holders"`
		// Lists do the same for rows that the code works on, and Counts for a number or a few
		// values, which often are only shown.
		Lists  []string `toml:"lists"`
		Counts []string `toml:"counts"`
		// Seldom lists those of Ends that read files and pipes, which fail seldom.
		Seldom []string `toml:"seldom"`
		// Visible functions change something as well, but their failure mostly shows up soon.
		Visible []string `toml:"visible"`
		// Finishes lists those of Serious that write the end of something when it is closed.
		Finishes []string `toml:"finishes"`
		// Single functions read the only row of an answer, and fail when there is none.
		Single []string `toml:"single"`
		// Prepares lists those of Serious whose failure makes a later call with the same path or
		// file fail too.
		Prepares []string `toml:"prepares"`
		// Wrappers return an error that holds the one they get.
		Wrappers []string `toml:"wrappers"`
		// Returns lists errors that library functions are known to return.
		Returns []Returns `toml:"returns"`
		// Same maps the second name of an error to the first.
		Same map[string]string `toml:"same"`
	} `toml:"errors"`
	Logging struct {
		// Loggers tell somebody about the errors they get.
		Loggers []string `toml:"loggers"`
		// Quiet functions begin a chain whose lines are notes for debugging.
		Quiet []string `toml:"quiet"`
		// Exits do so and end the process.
		Exits []string `toml:"exits"`
		// Writers count as loggers when they write to os.Stderr.
		Writers []string `toml:"writers"`
	} `toml:"logging"`
	Config struct {
		// Decoders fill a value from a configuration file or the environment.
		Decoders []string `toml:"decoders"`
		// Formats fill a value from data that may be configuration or anything else. Types
		// named like configuration count.
		Formats []string `toml:"formats"`
		// Documents are the decoders whose data may belong to another program.
		Documents []string `toml:"documents"`
		// Strict functions make a decoder refuse keys that the type does not have.
		Strict []string `toml:"strict"`
		// Servers ask a server, whose answer in one of Formats or Documents is no configuration.
		Servers []string `toml:"servers"`
		// Encoders write a value in a format for configuration.
		Encoders []string `toml:"encoders"`
		// GPGFlags are the flags that Git gives to a program in the place of gpg, which is one
		// that declares a flag of GPGMarks.
		GPGMarks []string `toml:"gpg_marks"`
		GPGFlags []string `toml:"gpg_flags"`
		// Shapes look at the fields of a type and not at the values in them.
		Shapes []string `toml:"shapes"`
		// Flags store a command line flag through a pointer.
		Flags []string `toml:"flags"`
		// Lookups read a flag by its name.
		Lookups []string `toml:"lookups"`
		// Named functions and types declare a flag by its name, and code can ask for it in the
		// same way.
		Named []string `toml:"named"`
		// Sweeps bring all flags to code that finds them by other names.
		Sweeps []string `toml:"sweeps"`
		// EnvSweeps find a setting in a variable of the environment with a longer name.
		EnvSweeps []string `toml:"env_sweeps"`
		// FlagNamers name a flag after the field that it fills.
		FlagNamers []string `toml:"flag_namers"`
		// Binders give a flag to code that asks for it by the name in the call.
		Binders []string `toml:"binders"`
		// Settings declare a setting of a configuration by its name, SettingLookups read one, and
		// SettingSweeps bring all settings to code that finds them by other names.
		Settings       []string `toml:"settings"`
		SettingLookups []string `toml:"setting_lookups"`
		SettingSweeps  []string `toml:"setting_sweeps"`
		// Values are fields that hold the value of a flag, whichever it is.
		Values []string `toml:"values"`
		// Builtin lists names of flags that a library looks at itself.
		Builtin []string `toml:"builtin"`
		// Commands give the flags that one command has for itself.
		Commands []string `toml:"commands"`
		// Deprecations tell the library, by the name of a flag, that it is deprecated.
		Deprecations []string `toml:"deprecations"`
	} `toml:"config"`
	Tests struct {
		// Neutral functions get the test and cannot make it fail.
		Neutral []string `toml:"neutral"`
		// Failing functions fail the test that runs without getting it.
		Failing []string `toml:"failing"`
		// Outside lists functions that reach files, processes and other machines.
		Outside []string `toml:"outside"`
		// Registers lists functions with which a package tells a library about itself.
		Registers []string `toml:"registers"`
	} `toml:"tests"`
	Values struct {
		// Carriers take values of any type and look at nothing in them.
		Carriers []string `toml:"carriers"`
		// Messages are interfaces without methods, whose values a library brings from one
		// part of a project to another.
		Messages []string `toml:"messages"`
		// Callers call methods of the values they get by the names of the methods.
		Callers []Caller `toml:"callers"`
	} `toml:"values"`
	Decoding struct {
		// Maps lists functions that fill a map[string]any from data in a format such as JSON.
		Maps []string `toml:"maps"`
	} `toml:"decoding"`
	HTTP struct {
		// Errors answer a request with a failure, Answers with anything.
		Errors  []string `toml:"errors"`
		Answers []string `toml:"answers"`
	} `toml:"http"`
	Printing struct {
		// Printers write their arguments as text, in the way of fmt.
		Printers []string `toml:"printers"`
	} `toml:"printing"`
	Stdlib struct {
		// Exact lists types of which two equal values are the same value.
		Exact []string `toml:"exact"`
		// Helpers are functions that projects write again by hand.
		Helpers []Helper `toml:"helpers"`
	} `toml:"stdlib"`
}

// Helper is a function of a library with the ways to write it by hand, see stdlib.toml.
type Helper struct {
	// Call is what to write instead.
	Call string `toml:"call"`
	// Go is the version that has the function, as "go1.21".
	Go string `toml:"go"`
	// Takes and Gives are the types of the arguments and of the results.
	Takes []string `toml:"takes"`
	Gives string   `toml:"gives"`
	// Exact is the placeholder of a type that must be in Stdlib.Exact, if any.
	Exact string `toml:"exact"`
	// Slight: the code is as short and clear as the call. It saves a helper, but is not worth
	// another body.
	Slight bool `toml:"slight"`
	// Note says when the call gives something else than the code.
	Note string   `toml:"note"`
	Code []string `toml:"code"`
}

// Caller says which methods some functions call on a value, and on what it holds.
type Caller struct {
	Functions []string `toml:"functions"`
	Methods   []string `toml:"methods"`
}

// Returns says which errors some functions return. Errors have names such as "io.EOF".
type Returns struct {
	Functions []string `toml:"functions"`
	Errors    []string `toml:"errors"`
}

// Load reads the built-in models and adds the ones of the project.
func Load(project Models) (*Models, error) {
	all := &Models{}
	names, err := fs.Glob(builtin, "*.toml")
	if err != nil {
		return nil, fmt.Errorf("built-in models: %w", err)
	}
	for _, name := range names {
		var m Models
		if _, err := toml.DecodeFS(builtin, name, &m); err != nil {
			return nil, fmt.Errorf("built-in model %s: %w", name, err)
		}
		merge(reflect.ValueOf(all).Elem(), reflect.ValueOf(m))
	}
	merge(reflect.ValueOf(all).Elem(), reflect.ValueOf(project))
	return all, nil
}

// merge adds the lists and maps of one Models to those of another.
func merge(to, from reflect.Value) {
	switch to.Kind() {
	case reflect.Struct:
		for i := range to.NumField() {
			merge(to.Field(i), from.Field(i))
		}
	case reflect.Slice:
		to.Set(reflect.AppendSlice(to, from))
	case reflect.Map:
		if to.IsNil() {
			to.Set(reflect.MakeMap(to.Type()))
		}
		for entry := from.MapRange(); entry.Next(); {
			to.SetMapIndex(entry.Key(), entry.Value())
		}
	default:
		panic("models: cannot merge a " + to.Kind().String())
	}
}

// Match tells whether one of the patterns names the function.
func Match(patterns []string, function string) bool {
	if function == "" {
		return false
	}
	for _, p := range patterns {
		if p == function || strings.Contains(p, "*") && matchStar(p, function) {
			return true
		}
	}
	return false
}

// matchStar lets a "*" stand for any text, except in the "(*" of a pointer receiver.
func matchStar(pattern, name string) bool {
	first := true
	for {
		star := wildcard(pattern)
		if star < 0 {
			return first && pattern == name || !first && strings.HasSuffix(name, pattern)
		}
		part := pattern[:star]
		at := strings.Index(name, part)
		if at < 0 || first && at != 0 {
			return false
		}
		name, pattern, first = name[at+len(part):], pattern[star+1:], false
	}
}

func wildcard(pattern string) int {
	for i := range len(pattern) {
		if pattern[i] == '*' && (i == 0 || pattern[i-1] != '(') {
			return i
		}
	}
	return -1
}
