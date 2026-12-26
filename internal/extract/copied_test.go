package extract

import (
	"go/parser"
	"go/token"
	"strings"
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
		{"a URL over two lines", "// This package is adapted from\n// https://github.com/moby/moby, Apache-2.0.\n", "example.com/m", true},
		{"a package of the standard library", "// This is a mildly adapted copy of debug/macho.\n", "golang.org/x/tools", true},
		{"a URL below the package clause", "package a\n\n// Take from https://github.com/tailwindlabs/tailwindcss/blob/main/colors.js\n\nimport \"fmt\"\n", "example.com/m", true},
		{"a URL at the first declaration", "package a\n\n// Taken from https://github.com/moby/moby.\nvar one = 1\n", "example.com/m", false},
		{"the Go project at home", "// Copyright 2011 The Go Authors.\n", "golang.org/x/tools", false},
	} {
		text := c.header
		if !strings.Contains(text, "package a") {
			text += "\npackage a\n"
		}
		f, err := parser.ParseFile(token.NewFileSet(), "a.go", text, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		if got := copied(f, c.module); got != c.want {
			t.Errorf("%s: copied = %v", c.name, got)
		}
	}
}
