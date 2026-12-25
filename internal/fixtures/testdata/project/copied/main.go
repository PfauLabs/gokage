// Command editor has code from other projects. Changes belong there, so it gets no findings.
package main

import (
	"errors"

	"example.com/editor/internal/about"
	"example.com/editor/internal/deep"
	"example.com/editor/internal/diff"
	"example.com/editor/internal/snapshot"
	"example.com/editor/internal/term"
	"example.com/editor/internal/third/fuzzy"
)

func main() {
	err := errors.Join(diff.Run(), fuzzy.Run(), deep.Run(), snapshot.Run(), term.Run(), about.Run())
	if err != nil {
		println(err.Error())
	}
}

func unused() {}
