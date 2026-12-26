// Package hotels has a filter for the price that nobody fills in, and an error that has nothing to
// say. City is set by the caller, order by a method, and total through its address.
package hotels

import (
	"errors"
	"fmt"
	"strconv"
)

// Options says what to look for.
type Options struct {
	City     string
	MinPrice int
}

type searchError struct {
	city string
	err  error
}

func (e *searchError) Error() string { return "search in " + e.city + ": " + fmt.Sprint(e.err) }

type query struct {
	order string
	total int
}

func (q *query) sort(by string) { q.order = by }

// Search gives the names of the hotels.
func Search(o Options) ([]string, error) {
	if o.City == "" {
		return nil, &searchError{city: "nowhere"}
	}
	q := &query{}
	q.sort("price")
	if _, err := fmt.Sscan("12", &q.total); err != nil {
		return nil, err
	}
	var out []string
	for i := range q.total {
		if o.MinPrice > 0 && i < o.MinPrice {
			continue
		}
		out = append(out, o.City+q.order+strconv.Itoa(i))
	}
	if len(out) == 0 {
		return nil, errors.New("nothing")
	}
	return out, nil
}
