// Package config reads gokage.toml and decides which rules run.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"

	"github.com/PfauLabs/gokage/internal/rule"
	"github.com/PfauLabs/gokage/models"
)

// FileName is the name of the configuration file at the root of the module or workspace.
const FileName = "gokage.toml"

// Selection is a choice of rules, from the command line or the file. A nil list means that
// nothing was said.
type Selection struct {
	Profiles     []rule.Profile
	Only, Ignore []*rule.Rule
}

// Config is the content of gokage.toml.
type Config struct {
	Selection
	// ExcludePaths are files without findings.
	ExcludePaths Globs
	// Generated are files without findings that count as generated code too.
	Generated Globs
	Public    Public
	// Tags are build tags.
	Tags []string
	// Models is the `[models]` table.
	Models models.Models

	enabled      map[*rule.Rule]bool
	ruleExcludes map[*rule.Rule]Globs
}

// Public says which exported names are public API.
type Public struct {
	// Mode is "auto", "none" or "all", or empty when Patterns decides.
	Mode     string
	Patterns Globs
}

// Load reads the configuration at root. Without a file it is the default one. The whole file is
// checked, also the parts that the command line overrides.
func Load(root string) (*Config, error) {
	c := &Config{
		Public:       Public{Mode: "auto"},
		enabled:      map[*rule.Rule]bool{},
		ruleExcludes: map[*rule.Rule]Globs{},
	}
	path := filepath.Join(root, FileName)
	text, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return nil, fmt.Errorf("cannot read the configuration: %w", err)
	}
	if err := c.parse(string(text)); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

// tables is a TOML table whose values are not decoded yet.
type tables map[string]toml.Primitive

// setter gives a TOML value to a function. The library adds the key and line to its error.
type setter func(value any) error

func (set setter) UnmarshalTOML(value any) error { return set(value) }

// parse sets the keys in the order of the file. Decoding into a struct would go through a map,
// so a file with two mistakes would give a different error each time, and the library does not
// tell the lines of unknown keys.
func (c *Config) parse(text string) error {
	var top tables
	md, err := toml.Decode(text, &top)
	if err != nil {
		return err
	}
	for _, key := range md.Keys() {
		if key[0] == "models" {
			continue
		}
		inside := top
		for _, name := range key[:len(key)-1] {
			var inner tables
			if err := md.PrimitiveDecode(inside[name], &inner); err != nil {
				return err
			}
			inside = inner
		}
		set := setter(func(value any) error { return c.set(key, value) })
		if err := md.PrimitiveDecode(inside[key[len(key)-1]], set); err != nil {
			return err
		}
	}
	if own, ok := top["models"]; ok {
		if err := md.PrimitiveDecode(own, &c.Models); err != nil {
			return err
		}
		for _, key := range md.Undecoded() {
			if key[0] == "models" {
				return fmt.Errorf("unknown key `%s`", key)
			}
		}
	}
	if c.Profiles != nil && c.Only != nil {
		return errors.New("set `profile` or `only`, not both")
	}
	return nil
}

func (c *Config) set(key toml.Key, value any) (err error) {
	if len(key) > 1 && key[0] == "rules" {
		return c.setRule(key, value)
	}
	switch key.String() {
	case "profile":
		if name, ok := value.(string); ok {
			value = []any{name}
		}
		c.Profiles, err = parsed(value, ParseProfiles)
	case "only":
		c.Only, err = parsed(value, ParseRules)
	case "ignore":
		c.Ignore, err = parsed(value, ParseRules)
	case "exclude_paths":
		c.ExcludePaths, err = parsed(value, parseGlobs)
	case "generated":
		c.Generated, err = parsed(value, parseGlobs)
	case "tags":
		c.Tags, err = list(value)
	case "api", "rules":
		err = table(value)
	case "api.public":
		c.Public, err = public(value)
	default:
		return errors.New("unknown key")
	}
	return err
}

func (c *Config) setRule(key toml.Key, value any) error {
	r, err := rule.ByName(key[1])
	if err != nil {
		return err
	}
	switch {
	case len(key) == 2:
		err = table(value)
	case len(key) == 3 && key[2] == "enabled":
		on, ok := value.(bool)
		if !ok {
			return errors.New("expected true or false")
		}
		c.enabled[r] = on
	case len(key) == 3 && key[2] == "exclude_paths":
		c.ruleExcludes[r], err = parsed(value, parseGlobs)
	default:
		return errors.New("unknown key")
	}
	return err
}

func table(value any) error {
	if _, ok := value.(map[string]any); !ok {
		return errors.New("expected a table")
	}
	return nil
}

func list(value any) ([]string, error) {
	values, ok := value.([]any)
	texts := make([]string, len(values))
	for i, v := range values {
		if texts[i], ok = v.(string); !ok {
			break
		}
	}
	if !ok {
		return nil, errors.New("expected a list of strings")
	}
	return texts, nil
}

func parsed[T any](value any, parse func([]string) (T, error)) (T, error) {
	texts, err := list(value)
	if err != nil {
		var none T
		return none, err
	}
	return parse(texts)
}

func public(value any) (Public, error) {
	mode, ok := value.(string)
	if !ok {
		patterns, err := parsed(value, parseGlobs)
		return Public{Patterns: patterns}, err
	}
	if mode != "auto" && mode != "none" && mode != "all" {
		return Public{}, fmt.Errorf("unknown value `%s` (known values: auto, none, all, or a list of patterns)", mode)
	}
	return Public{Mode: mode}, nil
}

// Excluded tells whether findings of the rule in the file are dropped.
func (c *Config) Excluded(r *rule.Rule, file string) bool {
	return c.ExcludePaths.Match(file) || c.Generated.Match(file) || c.ruleExcludes[r].Match(file)
}
