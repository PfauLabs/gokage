// Package shop knows when and where the items are sold.
package shop

import (
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Shop is one of many.
type Shop struct {
	Name, Label string
	Shelves     []string
	Rooms       int
	Owner       *Owner
	Opened      time.Time
}

// Stall is a table on the market.
type Stall struct {
	*Owner
	*Place
}

// Place may be unknown.
type Place struct{ Street string }

// Near would need the place even when the list is empty.
func (s Stall) Near(streets []string) bool {
	for _, have := range streets {
		if have == s.Street {
			return true
		}
	}
	return false
}

// Owner may be nobody.
type Owner struct{ Name string }

const maxRooms = 12

var (
	openDays = []string{"Monday", "Friday"}
	prices   = map[string]int{"tea": 3, "ink": 7}
)

// Open tells whether somebody is there. The name says more than the call.
func Open(day string) bool {
	for _, d := range openDays {
		if d == day {
			return true
		}
	}
	return false
}

// Has looks for a shelf.
func (s Shop) Has(shelf string) bool {
	for i := range s.Shelves {
		if s.Shelves[i] == shelf {
			return true
		}
	}
	return false
}

// Sign is what people read at the door.
func (s Shop) Sign() string {
	if s.Label != "" {
		return s.Label
	}
	return s.Name
}

// Title is the first name that somebody gave to the shop.
func (s *Shop) Title() string {
	for _, name := range []string{s.Label, s.Name, "shop"} {
		if name != "" {
			return name
		}
	}
	return ""
}

// Size is the number of rooms, of which nobody believes more than twelve.
func (s Shop) Size() int {
	if s.Rooms > maxRooms {
		return maxRooms
	}
	return s.Rooms
}

// Goods are all things with a price.
func Goods() []string {
	goods := make([]string, 0, len(prices))
	for name := range prices {
		goods = append(goods, name)
	}
	sort.Strings(goods)
	return goods
}

// Listed looks into a text such as "tea,ink".
func Listed(goods, name string) bool {
	for _, g := range strings.Split(goods, ",") {
		if g == name {
			return true
		}
	}
	return false
}

// Copy is for those who want to change the list.
func (s *Shop) Copy() []string {
	if len(s.Shelves) == 0 {
		return nil
	}
	return append([]string(nil), s.Shelves...)
}

// Line has all shelves.
func (s *Shop) Line() string {
	line := ""
	for i, shelf := range s.Shelves {
		if i > 0 {
			line += ", "
		}
		line += shelf
	}
	return line
}

// Contact would need the owner even when the list is empty.
func (s Shop) Contact(names []string) bool {
	for _, have := range names {
		if have == s.Owner.Name {
			return true
		}
	}
	return false
}

// First would need a shelf even when the list is empty.
func (s Shop) First(names []string) bool {
	for _, have := range names {
		if have == s.Shelves[0] {
			return true
		}
	}
	return false
}

// Home would look at the environment even when the list is empty.
func (s Shop) Home(names []string) bool {
	for _, have := range names {
		if have == os.Getenv("SHOP") {
			return true
		}
	}
	return false
}

// Year would write the time even when the list is empty.
func (s Shop) Year(years []string) bool {
	for _, have := range years {
		if have == s.Opened.Format("2006") {
			return true
		}
	}
	return false
}

// Share would divide by zero even when the list is empty.
func Share(shares []string, all, rooms int) bool {
	for _, have := range shares {
		if have == strconv.Itoa(all/rooms) {
			return true
		}
	}
	return false
}

// Number counts the rooms down while it writes them.
func (s *Shop) Number() string {
	if s.Rooms == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for s.Rooms > 0 {
		i--
		buf[i] = byte('0' + s.Rooms%10)
		s.Rooms /= 10
	}
	return string(buf[i:])
}

// Drinks tells whether people get something to drink here, and keeps its name for that.
// One line is as good as another.
func Drinks(text, drink string) bool { return strings.Index(text, drink) >= 0 }

// names is a list with a type.
type names []string

func (n names) String() string { return strings.Join(n, " ") }

// Prices has a line for each thing.
func Prices(extra map[string]int) string {
	var out strings.Builder
	keys := make([]string, 0, len(prices))
	for name := range prices {
		keys = append(keys, name)
	}
	sort.Strings(keys)
	for _, name := range keys {
		out.WriteString(name + "\n")
	}
	var more names
	for name := range extra {
		more = append(more, name)
	}
	sort.Strings(more)
	out.WriteString(more.String())
	var backwards []string
	for name := range extra {
		backwards = append(backwards, name)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(backwards)))
	return out.String() + strings.Join(backwards, " ")
}
