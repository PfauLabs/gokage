// Package cli reads the command line.
package cli

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/PfauLabs/gokage/internal/config"
)

// Command is what gokage is asked to do.
type Command int

// The commands; Check is the default.
const (
	Check Command = iota
	Fix
	Help
	Version
)

// Format is the form of the report.
type Format string

// The formats.
const (
	Text  Format = "text"
	JSON  Format = "json"
	SARIF Format = "sarif"
)

// Color says when text output has colors.
type Color string

// The color modes.
const (
	Auto   Color = "auto"
	Always Color = "always"
	Never  Color = "never"
)

// Enabled decides for output to standard output. Auto means on a terminal, unless NO_COLOR is set.
func (c Color) Enabled() bool {
	if c != Auto {
		return c == Always
	}
	info, err := os.Stdout.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0 && os.Getenv("NO_COLOR") == ""
}

// Options is a parsed command line.
type Options struct {
	Command Command
	// Dir is the directory to check, "." by default.
	Dir string
	// Rules is the choice of rules, for config.Selected.
	Rules config.Selection
	// Baseline and WriteBaseline are paths, or empty.
	Baseline, WriteBaseline string
	// Since is the git revision whose findings are left out, or empty.
	Since  string
	Format Format
	Color  Color
	// Tags are build tags.
	Tags []string
	// DryRun and AllowDirty belong to Fix.
	DryRun, AllowDirty bool
}

// Parse reads the arguments after the program name.
func Parse(args []string) (*Options, error) {
	o := &Options{Format: Text, Color: Auto}
	command, onlyDirs := "", false
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		switch {
		case arg == "--" && !onlyDirs:
			onlyDirs = true
		case strings.HasPrefix(arg, "--") && !onlyDirs:
			flag, value, inline := strings.Cut(arg, "=")
			if takesValue(flag) {
				if !inline {
					if len(args) == 0 {
						return nil, fmt.Errorf("%s needs a value", flag)
					}
					value, args = args[0], args[1:]
				}
				if value == "" && (strings.HasSuffix(flag, "baseline") || flag == "--since") {
					return nil, fmt.Errorf("%s needs a value", flag)
				}
				if err := o.setValue(flag, value); err != nil {
					return nil, err
				}
				continue
			}
			if !o.setSwitch(flag, command) {
				return nil, fmt.Errorf("unknown option `%s`", flag)
			}
			if inline {
				return nil, fmt.Errorf("`%s` does not take a value", flag)
			}
			if o.Command == Help || o.Command == Version {
				return o, nil
			}
		case strings.HasPrefix(arg, "-") && arg != "-" && !onlyDirs:
			switch arg {
			case "-h":
				o.Command = Help
			case "-V":
				o.Command = Version
			default:
				return nil, fmt.Errorf("unknown option `%s`", arg)
			}
			return o, nil
		case command == "" && o.Dir == "" && (arg == "check" || arg == "fix"):
			command = arg
			if arg == "fix" {
				o.Command = Fix
			}
		case o.Dir != "":
			return nil, fmt.Errorf("unexpected argument `%s`", arg)
		default:
			info, err := os.Stat(arg)
			if err != nil {
				return nil, fmt.Errorf("unknown command or path `%s`", arg)
			}
			if !info.IsDir() {
				return nil, fmt.Errorf("`%s` is not a directory", arg)
			}
			o.Dir = arg
		}
	}
	if o.Command == Fix && o.WriteBaseline != "" {
		return nil, errors.New("`gokage fix` does not write a baseline")
	}
	if o.Since != "" && (o.Command == Fix || o.WriteBaseline != "") {
		return nil, errors.New("--since only works with `gokage check` that reports findings")
	}
	if o.Dir == "" {
		o.Dir = "."
	}
	return o, nil
}

func takesValue(flag string) bool {
	switch flag {
	case "--profile", "--only", "--ignore", "--baseline", "--write-baseline", "--since", "--format", "--color", "--tags":
		return true
	}
	return false
}

// setSwitch sets a flag without a value and reports whether there is such a flag.
func (o *Options) setSwitch(flag, command string) bool {
	switch {
	case flag == "--help":
		o.Command = Help
	case flag == "--version":
		o.Command = Version
	case flag == "--json":
		o.Format = JSON
	case flag == "--dry-run" && command == "fix":
		o.DryRun = true
	case flag == "--allow-dirty" && command == "fix":
		o.AllowDirty = true
	default:
		return false
	}
	return true
}

func (o *Options) setValue(flag, value string) error {
	switch flag {
	case "--profile":
		profiles, err := config.ParseProfiles(names(value))
		if err != nil {
			return err
		}
		o.Rules.Profiles = append(o.Rules.Profiles, profiles...)
	case "--only":
		rules, err := config.ParseRules(names(value))
		if err != nil {
			return err
		}
		o.Rules.Only = append(o.Rules.Only, rules...)
	case "--ignore":
		rules, err := config.ParseRules(names(value))
		if err != nil {
			return err
		}
		o.Rules.Ignore = append(o.Rules.Ignore, rules...)
	case "--baseline":
		o.Baseline = value
	case "--write-baseline":
		o.WriteBaseline = value
	case "--since":
		o.Since = value
	case "--format":
		o.Format = Format(value)
		if o.Format != Text && o.Format != JSON && o.Format != SARIF {
			return fmt.Errorf("unknown format `%s` (known formats: text, json, sarif)", value)
		}
	case "--color":
		o.Color = Color(value)
		if o.Color != Auto && o.Color != Always && o.Color != Never {
			return fmt.Errorf("unknown color mode `%s` (known modes: auto, always, never)", value)
		}
	case "--tags":
		// The go command takes spaces too.
		o.Tags = append(o.Tags, names(strings.ReplaceAll(value, " ", ","))...)
	}
	return nil
}

// names splits a list at its commas.
func names(list string) []string {
	var found []string
	for name := range strings.SplitSeq(list, ",") {
		if name = strings.TrimSpace(name); name != "" {
			found = append(found, name)
		}
	}
	return found
}
