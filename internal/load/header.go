package load

import (
	"bytes"
	"crypto/sha256"
	"go/ast"
	"go/token"
	"slices"
	"strconv"
)

// withoutBodies replaces the bodies of the functions that a file declares with space, apart from
// those that keep wants. Importers do not look at them, and parsing them takes most of the time.
// All places stay the same.
func withoutBodies(src []byte, keep func(body []byte) bool) []byte {
	out := src
	for _, b := range bodiesOf(src) {
		if keep(src[b.from:b.to]) {
			continue
		}
		if &out[0] == &src[0] {
			out = slices.Clone(src)
		}
		for i, c := range out[b.from:b.to] {
			if c != '\n' {
				out[b.from+i] = ' '
			}
		}
	}
	return out
}

// headerSum is the hash of a file without the bodies. While it stays the same, importers of the
// package see the same.
func headerSum(src []byte) (sum [sha256.Size]byte) {
	h := sha256.New()
	at := 0
	for _, b := range bodiesOf(src) {
		h.Write(src[at:b.from])
		at = b.to
	}
	h.Write(src[at:])
	h.Sum(sum[:0])
	return sum
}

type span struct{ from, to int }

// bodiesOf finds what stands between the braces of the functions that a file declares. It finds
// nothing in a file that it does not understand.
func bodiesOf(src []byte) []span {
	var out []span
	s := goScanner{src: src}
	first := true // nothing but space and comments since the last declaration
	for s.at < len(src) {
		word := s.next()
		begins := first
		first = s.depth == 0 && (word == "\n" || word == ";" || word == "" && first)
		switch {
		case word == "func" && begins:
			if from, to := s.body(); from < to {
				out = append(out, span{from, to})
			}
		case word == "(" || word == "[" || word == "{":
			s.depth++
		case word == ")" || word == "]" || word == "}":
			s.depth--
		}
		if s.broken || s.depth < 0 {
			return nil
		}
	}
	return out
}

// goScanner goes through Go source just well enough to find matching brackets.
type goScanner struct {
	src    []byte
	at     int
	depth  int
	broken bool
}

// body goes from the word func to the end of the function and gives the place of what is between
// its braces. The place is empty for a function without a body, and for a type.
func (s *goScanner) body() (from, to int) {
	inside := 0 // parentheses and square brackets, or the braces of a type
	previous := "func"
	for s.at < len(s.src) {
		word := s.next()
		switch word {
		case "(", "[":
			inside++
		case ")", "]":
			inside--
		case "\n", ";":
			if inside == 0 {
				return 0, 0
			}
		case "{":
			if inside > 0 || previous == "struct" || previous == "interface" {
				s.skip()
				break
			}
			from = s.at
			s.skip()
			return from, s.at - 1
		case "}":
			s.broken = true
		}
		if s.broken || inside < 0 {
			s.broken = true
			return 0, 0
		}
		if word != "\n" && word != "" {
			previous = word
		}
	}
	return 0, 0
}

// skip goes behind the brace that closes the one before.
func (s *goScanner) skip() {
	for open := 1; open > 0; {
		if s.at >= len(s.src) {
			s.broken = true
			return
		}
		switch s.next() {
		case "{":
			open++
		case "}":
			open--
		}
	}
}

// next gives the next word, bracket, semicolon or line break. Everything else is "".
func (s *goScanner) next() string {
	src, start := s.src, s.at
	c := src[start]
	s.at++
	switch {
	case c == '"' || c == '\'':
		for s.at < len(src) && src[s.at] != c && src[s.at] != '\n' {
			if src[s.at] == '\\' {
				s.at++
			}
			s.at++
		}
		s.at++
	case c == '`':
		s.find("`")
	case c == '/' && s.at < len(src) && src[s.at] == '/':
		if i := bytes.IndexByte(src[s.at:], '\n'); i >= 0 {
			s.at += i // the line break counts
		} else {
			s.at = len(src)
		}
	case c == '/' && s.at < len(src) && src[s.at] == '*':
		s.at++
		s.find("*/")
	case isLetter(c):
		for s.at < len(src) && (isLetter(src[s.at]) || '0' <= src[s.at] && src[s.at] <= '9') {
			s.at++
		}
		switch word := src[start:s.at]; {
		case string(word) == "func":
			return "func"
		case string(word) == "struct":
			return "struct"
		case string(word) == "interface":
			return "interface"
		}
		return "a word"
	case bytes.IndexByte([]byte("(){}[];\n"), c) >= 0:
		return string(src[start:s.at])
	}
	return ""
}

func (s *goScanner) find(end string) {
	i := bytes.Index(s.src[s.at:], []byte(end))
	if i < 0 {
		s.broken, s.at = true, len(s.src)
		return
	}
	s.at += i + len(end)
}

func isLetter(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || c == '_' || c >= 0x80
}

// trim leaves of a file what its importers need to know the types: no bodies, no values of
// variables that have a type, and no imports that only those use. nameOf gives the name of an
// imported package, "" if it is not known.
func trim(file *ast.File, nameOf func(path string) string) {
	used := map[string]bool{}
	for _, d := range file.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Body != nil {
				d.Body = &ast.BlockStmt{Lbrace: d.Body.Lbrace, Rbrace: d.Body.Rbrace}
			}
		case *ast.GenDecl:
			if d.Tok == token.IMPORT {
				continue
			}
			d.Specs = slices.DeleteFunc(d.Specs, func(spec ast.Spec) bool {
				v, ok := spec.(*ast.ValueSpec)
				if ok && d.Tok == token.VAR && v.Type != nil {
					v.Values = nil
				}
				return ok && d.Tok == token.VAR && !slices.ContainsFunc(v.Names, func(id *ast.Ident) bool { return id.Name != "_" })
			})
		}
		ast.Inspect(d, func(n ast.Node) bool {
			if lit, ok := n.(*ast.FuncLit); ok {
				lit.Body = &ast.BlockStmt{Lbrace: lit.Body.Lbrace, Rbrace: lit.Body.Rbrace}
			}
			if sel, ok := n.(*ast.SelectorExpr); ok {
				if x, ok := sel.X.(*ast.Ident); ok {
					used[x.Name] = true
				}
			}
			return true
		})
	}
	needless := func(spec *ast.ImportSpec) bool {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return false
		}
		name := nameOf(path)
		if spec.Name != nil {
			name = spec.Name.Name
		}
		return name != "" && name != "." && path != "C" && !used[name]
	}
	file.Imports = slices.DeleteFunc(file.Imports, needless)
	for _, d := range file.Decls {
		if d, ok := d.(*ast.GenDecl); ok && d.Tok == token.IMPORT {
			d.Specs = slices.DeleteFunc(d.Specs, func(s ast.Spec) bool { return needless(s.(*ast.ImportSpec)) })
		}
	}
	file.Decls = slices.DeleteFunc(file.Decls, func(d ast.Decl) bool {
		group, ok := d.(*ast.GenDecl)
		return ok && len(group.Specs) == 0
	})
}
