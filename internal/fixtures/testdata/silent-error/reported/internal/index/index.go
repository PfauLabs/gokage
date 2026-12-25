// Package index finds words.
//
// In Words, a strings.Builder never fails, a number is left alone, and the code asks whether
// there is a first entry before it uses it. The last entry is used without a look. It is nil
// when the text is malformed. The limit comes from a function that never fails.
package index

import (
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"strings"
)

type entry struct{ Word string }

// Words counts them.
func Words(text string) (int, error) {
	var b strings.Builder
	_, _ = b.WriteString(text)
	n, _ := strconv.Atoi(text)
	first, _ := decode(text)
	if first == nil {
		return n, nil
	}
	last, _ := decode(text + "}")
	limit, _ := limits()
	_, err := decode(first.Word)
	return n + len(first.Word) + len(last.Word) + len(limit.Word), err
}

func decode(text string) (*entry, error) {
	var e entry
	if err := json.Unmarshal([]byte(text), &e); err != nil {
		return nil, err
	}
	return &e, nil
}

// limits always gives nil.
func limits() (*entry, error) {
	return &entry{Word: "limit"}, nil
}

// lengths reads a table. One that does not parse looks like one without words.
func lengths(text string) (map[string]int, error) {
	if text == "" {
		return nil, errors.New("no text")
	}
	var out map[string]int
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		return nil, nil
	}
	return out, nil
}

func init() {
	if _, err := lengths(os.Args[0]); err != nil {
		os.Exit(1)
	}
}
