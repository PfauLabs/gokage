package rules

import (
	"fmt"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
)

// slipWords has a message for each kind of slip, about the target and what stands there.
var slipWords = map[facts.SlipKind]string{
	facts.SlipFlag:  "flag `%s` sets `%s`",
	facts.SlipTag:   "field `%s` has the tag `%s`",
	facts.SlipGuard: "the code asks for `%s` and then uses `%s`",
}

// forgottenRename reports copies of a line in which one name was not changed.
func forgottenRename(c *context) []*diag.Finding {
	var out []*diag.Finding
	for _, pkg := range c.Sorted() {
		for i := range pkg.Slips {
			s := &pkg.Slips[i]
			if s.Explained || !maintained(pkg, s.Pos.File) {
				continue
			}
			f := &diag.Finding{
				Key: fmt.Sprintf("%s %s %s", holder(pkg, s.From), s.Target, s.Have), At: program.Place(pkg, s.Pos),
				Message:  fmt.Sprintf(slipWords[s.Kind]+", like its neighbour", s.Target, s.Have),
				Evidence: []string{fmt.Sprintf("`%s` has its own place at %s", s.Have, posPlace(pkg, s.Right)), fmt.Sprintf("there is `%s` of the same type, and nothing here uses it", s.Want)},
				Fix:      fmt.Sprintf("write `%s`", s.Want),
				LegitIf:  "both are meant to have the same value",
			}
			if s.Kind == facts.SlipTag {
				f.Evidence = []string{fmt.Sprintf("`%s` has its own place at %s", s.Have, posPlace(pkg, s.Right)), "a library that reads the tag fills only one of the two, or gives up"}
				f.Fix = fmt.Sprintf("give `%s` a name of its own", s.Target)
				f.LegitIf = "both are meant to have the same name"
			}
			out = append(out, f)
		}
	}
	return numbered(out)
}
