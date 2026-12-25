package config

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/rule"
)

// ParseProfiles reads names of profiles; "all" stands for every one.
func ParseProfiles(names []string) ([]rule.Profile, error) {
	profiles := []rule.Profile{}
	for _, name := range names {
		switch p := rule.Profile(name); {
		case name == "all":
			profiles = append(profiles, rule.Profiles...)
		case slices.Contains(rule.Profiles, p):
			profiles = append(profiles, p)
		default:
			var known strings.Builder
			for _, p := range rule.Profiles {
				known.WriteString(string(p) + ", ")
			}
			return nil, fmt.Errorf("unknown profile `%s` (known profiles: %sall)", name, known.String())
		}
	}
	return profiles, nil
}

// ParseRules reads names of rules.
func ParseRules(names []string) ([]*rule.Rule, error) {
	rules := []*rule.Rule{}
	for _, name := range names {
		r, err := rule.ByName(name)
		if err != nil {
			return nil, err
		}
		rules = append(rules, r)
	}
	return rules, nil
}

// Selected returns the rules to run, in the order of rule.All.
//
// Only on the command line replaces every other choice but its own Ignore. Otherwise the
// profiles of the command line, else Only or the profiles of the file, else slop and
// architecture make the start. `enabled` in the file adds and removes rules, and both Ignore
// lists remove some.
func Selected(cli Selection, file *Config) ([]*rule.Rule, error) {
	profiles := []rule.Profile{rule.Slop, rule.Architecture}
	only := cli.Only
	switch {
	case cli.Only != nil:
	case cli.Profiles != nil:
		profiles = cli.Profiles
	case file.Only != nil:
		only = file.Only
	case file.Profiles != nil:
		profiles = file.Profiles
	}

	var selected []*rule.Rule
	for _, r := range rule.All {
		on := slices.Contains(profiles, r.Profile)
		if only != nil {
			on = slices.Contains(only, r)
		}
		if cli.Only == nil {
			if enabled, ok := file.enabled[r]; ok {
				on = enabled
			}
			on = on && !slices.Contains(file.Ignore, r)
		}
		if on && !slices.Contains(cli.Ignore, r) {
			selected = append(selected, r)
		}
	}
	if len(selected) == 0 {
		return nil, errors.New("no rule is selected; choose some with `--profile` or `--only` (experimental rules run only on request)")
	}
	return selected, nil
}
