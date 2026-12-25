// Package models holds what gokage knows about libraries: which errors mean nothing, what
// fills a value from a file or from flags. The knowledge is data, so that projects can add
// their own in gokage.toml.
package models

import (
	"embed"
	"fmt"
	"io/fs"
	"maps"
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
		// Rows functions read one row of the answer of a database.
		Rows []string `toml:"rows"`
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
		// Encoders write a value in a format for configuration.
		Encoders []string `toml:"encoders"`
		// Flags store a command line flag through a pointer.
		Flags []string `toml:"flags"`
		// Lookups read a flag by its name.
		Lookups []string `toml:"lookups"`
		// Named functions and types declare a flag by its name, and code can ask for it in the
		// same way.
		Named []string `toml:"named"`
		// Sweeps bring all flags to code that finds them by other names.
		Sweeps []string `toml:"sweeps"`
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
	} `toml:"values"`
	Decoding struct {
		// Maps lists functions that fill a map[string]any from data in a format such as JSON.
		Maps []string `toml:"maps"`
	} `toml:"decoding"`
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
		all.add(&m)
	}
	all.add(&project)
	return all, nil
}

func (m *Models) add(o *Models) {
	m.Errors.Harmless = append(m.Errors.Harmless, o.Errors.Harmless...)
	m.Errors.Serious = append(m.Errors.Serious, o.Errors.Serious...)
	m.Errors.Decoders = append(m.Errors.Decoders, o.Errors.Decoders...)
	m.Errors.Rows = append(m.Errors.Rows, o.Errors.Rows...)
	m.Errors.Single = append(m.Errors.Single, o.Errors.Single...)
	m.Errors.Prepares = append(m.Errors.Prepares, o.Errors.Prepares...)
	m.Errors.Wrappers = append(m.Errors.Wrappers, o.Errors.Wrappers...)
	m.Errors.Returns = append(m.Errors.Returns, o.Errors.Returns...)
	if m.Errors.Same == nil {
		m.Errors.Same = map[string]string{}
	}
	maps.Copy(m.Errors.Same, o.Errors.Same)
	m.Logging.Loggers = append(m.Logging.Loggers, o.Logging.Loggers...)
	m.Logging.Exits = append(m.Logging.Exits, o.Logging.Exits...)
	m.Logging.Writers = append(m.Logging.Writers, o.Logging.Writers...)
	m.Config.Decoders = append(m.Config.Decoders, o.Config.Decoders...)
	m.Config.Formats = append(m.Config.Formats, o.Config.Formats...)
	m.Config.Documents = append(m.Config.Documents, o.Config.Documents...)
	m.Config.Strict = append(m.Config.Strict, o.Config.Strict...)
	m.Config.Encoders = append(m.Config.Encoders, o.Config.Encoders...)
	m.Config.Flags = append(m.Config.Flags, o.Config.Flags...)
	m.Config.Lookups = append(m.Config.Lookups, o.Config.Lookups...)
	m.Config.Named = append(m.Config.Named, o.Config.Named...)
	m.Config.Sweeps = append(m.Config.Sweeps, o.Config.Sweeps...)
	m.Config.Settings = append(m.Config.Settings, o.Config.Settings...)
	m.Config.SettingLookups = append(m.Config.SettingLookups, o.Config.SettingLookups...)
	m.Config.SettingSweeps = append(m.Config.SettingSweeps, o.Config.SettingSweeps...)
	m.Config.Values = append(m.Config.Values, o.Config.Values...)
	m.Config.Builtin = append(m.Config.Builtin, o.Config.Builtin...)
	m.Config.Commands = append(m.Config.Commands, o.Config.Commands...)
	m.Config.Deprecations = append(m.Config.Deprecations, o.Config.Deprecations...)
	m.Tests.Neutral = append(m.Tests.Neutral, o.Tests.Neutral...)
	m.Tests.Outside = append(m.Tests.Outside, o.Tests.Outside...)
	m.Tests.Registers = append(m.Tests.Registers, o.Tests.Registers...)
	m.Values.Carriers = append(m.Values.Carriers, o.Values.Carriers...)
	m.Values.Messages = append(m.Values.Messages, o.Values.Messages...)
	m.Decoding.Maps = append(m.Decoding.Maps, o.Decoding.Maps...)
	m.Stdlib.Exact = append(m.Stdlib.Exact, o.Stdlib.Exact...)
	m.Stdlib.Helpers = append(m.Stdlib.Helpers, o.Stdlib.Helpers...)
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
