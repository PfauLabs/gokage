package cli

import (
	"fmt"
	"strings"

	"github.com/PfauLabs/gokage/internal/config"
	"github.com/PfauLabs/gokage/internal/rule"
)

const usage = `usage: gokage [check] [<directory>] [options]
       gokage fix [<directory>] [options] [--dry-run] [--allow-dirty]

Lints the Go module or workspace at <directory>, the current one by default, in
one build configuration: GOOS and GOARCH of the environment and the tags of
--tags.

Rule selection:
  --profile <profiles>     slop, architecture, experimental or all; repeat or
                           separate with commas; slop and architecture by
                           default
  --only <rules>           run exactly these rules
  --ignore <rules>         skip these rules

%s
  %s at the root of the module or workspace sets the same choices;
  flags override it.

Findings:
  --since <revision>       report only what is new since the branch left
                           <revision>, such as origin/main; HEAD is the last
                           commit
  --baseline <file>        hide findings recorded in <file>, report new ones
  --write-baseline <file>  record the current findings in <file> and pass
  --format <format>        text (default), json or sarif
  --json                   same as --format json
  --color <when>           auto (default: on a terminal, unless NO_COLOR is
                           set), always or never; colors text output

Build:
  --tags <tags>            build tags; repeat or separate with commas

Fix:
  gokage fix               make the changes that findings of the selected rules
                           ask for where gokage can, and count the findings
                           left for a person
  --dry-run                only report what would change
  --allow-dirty            fix a work tree with uncommitted changes

  -h, --help  -V, --version

Suppress a finding with a reason, above it or at the end of its line:
  //gokage:ignore <rule>[,<rule>] <reason>
  //gokage:ignore-file <rule>[,<rule>] <reason>    for the whole file
`

// Usage is the help text.
func Usage() string {
	var rules strings.Builder
	for _, p := range rule.Profiles {
		var names []string
		for _, r := range rule.All {
			if r.Profile == p {
				names = append(names, r.Name)
			}
		}
		if len(names) > 0 {
			writeRules(&rules, p, names)
		}
	}
	return fmt.Sprintf(usage, rules.String(), config.FileName)
}

// writeRules writes the profile and its rules in lines of at most 80 columns.
func writeRules(out *strings.Builder, p rule.Profile, names []string) {
	line := fmt.Sprintf("  %-14s", p+":")
	for i, name := range names {
		if i < len(names)-1 {
			name += ","
		}
		if len(line)+1+len(name) > 80 {
			out.WriteString(line + "\n")
			line = strings.Repeat(" ", 16)
		}
		line += " " + name
	}
	out.WriteString(line + "\n")
}
