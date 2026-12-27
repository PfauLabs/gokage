package rules

import (
	"fmt"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/program"
)

// channelUses counts what production code and tests do with a channel, and has the first place of each.
type channelUses struct {
	times [2][facts.ChannelElsewhere + 1]int
	first [2][facts.ChannelElsewhere + 1]string
}

func (u *channelUses) any(how ...facts.ChannelHow) bool {
	for _, h := range how {
		if u.times[0][h] > 0 {
			return true
		}
	}
	return false
}

// deadChannel reports channels in fields and variables of which the code uses one side only.
func deadChannel(c *context) []*diag.Finding {
	uses := map[program.ID]*channelUses{}
	for _, pkg := range c.Sorted() {
		for _, u := range pkg.Channels {
			id := pkg.ID(u.Var)
			if uses[id] == nil {
				uses[id] = &channelUses{}
			}
			test := 0
			if pkg.Files[u.Pos.File].Test || pkg.TestSupport {
				test = 1
			}
			if uses[id].times[test][u.How]++; uses[id].times[test][u.How] == 1 {
				uses[id].first[test][u.How] = posPlace(pkg, u.Pos)
			}
		}
	}
	var out []*diag.Finding
	for _, s := range c.Symbols {
		u := uses[s.ID]
		if u == nil || !s.Handwritten() || s.Decl.Planned || s.Decl.Unused || s.Decl.Kept || c.IsPublic(s) || c.UsedUnseen(s) ||
			u.any(facts.ChannelElsewhere) || u.times[1][facts.ChannelElsewhere] > 0 || c.isDouble(s.ID) || examples.MatchString(s.File.Path) {
			continue
		}
		name := "`" + c.Display(s.ID) + "`"
		f := &diag.Finding{Key: s.Name, At: c.At(s.ID), LegitIf: "the code for the other side is about to come"}
		const receive, send, closes = facts.ChannelReceive, facts.ChannelSend, facts.ChannelClose
		switch {
		case u.any(receive) && !u.any(send, closes):
			f.Message = fmt.Sprintf("code waits for the channel %s, but nothing sends on it or closes it", name)
			f.Evidence = []string{"it waits at " + u.first[0][receive]}
			f.Fix = fmt.Sprintf("close %s or send on it where the thing happens that the code waits for, or delete it with that code", name)
			if u.times[1][send]+u.times[1][closes] > 0 {
				f.Evidence = append(f.Evidence, "only tests do")
			}
		case u.any(send) && !u.any(receive) && u.times[1][receive] == 0: // tests that receive wait for the code
			f.Message = fmt.Sprintf("code sends on the channel %s, but nothing receives from it", name)
			f.Evidence = []string{"it sends at " + u.first[0][send]}
			f.Fix = fmt.Sprintf("receive from %s where the values matter, or delete it with the code that sends", name)
		default:
			continue
		}
		if !u.any(facts.ChannelMake) {
			f.Evidence = append(f.Evidence, "nothing makes the channel either, and a nil channel blocks forever")
		}
		out = append(out, f)
	}
	return out
}
