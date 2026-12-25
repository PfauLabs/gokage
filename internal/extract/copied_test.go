package extract

import (
	"go/parser"
	"go/token"
	"testing"
)

func TestCopied(t *testing.T) {
	const apache = `// Copyright 2015 The etcd Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
`
	for _, c := range []struct {
		name, header, module string
		want                 bool
	}{
		{"the Apache header", apache, "example.com/m", false},
		{"prose", "// Command snap keeps a copy of the database.\n", "example.com/m", false},
		{"statistics", "// Package load prints a table derived from the input/output statistics.\n", "example.com/m", false},
		{"a file", "// Package users lists the names taken from /etc/passwd.\n", "example.com/m", false},
		{"a repository", "// Copied from github.com/moby/moby/pkg/filenotify.\n", "example.com/m", true},
		{"a URL over two lines", "// This package is adapted from\n// https://github.com/moby/moby, Apache-2.0.\n", "example.com/m", true},
		{"a package of the standard library", "// This is a mildly adapted copy of debug/macho.\n", "golang.org/x/tools", true},
		{"the Go project elsewhere", "// Copyright 2011 The Go Authors.\n", "example.com/m", true},
		{"the Go project at home", "// Copyright 2011 The Go Authors.\n", "golang.org/x/tools", false},
	} {
		f, err := parser.ParseFile(token.NewFileSet(), "a.go", c.header+"\npackage a\n", parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		if got := copied(f, c.module); got != c.want {
			t.Errorf("%s: copied = %v", c.name, got)
		}
	}
}
