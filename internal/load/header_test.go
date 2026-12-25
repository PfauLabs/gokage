package load

import (
	"bytes"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func none([]byte) bool { return false }

func TestWithoutBodies(t *testing.T) {
	for _, tt := range []struct{ name, src, want string }{
		{"function", "func f() { g() }\nvar x int", "func f() {     }\nvar x int"},
		{"lines stay", "func f() {\n\tg()\n}\n", "func f() {\n    \n}\n"},
		{"type literals before the body", "func f(a struct{ b int }) interface{ M() } { g() }", "func f(a struct{ b int }) interface{ M() } {     }"},
		{"map of structs", "func f() map[string]struct{} { return nil }", "func f() map[string]struct{} {            }"},
		{"type parameters", "func f[T interface{ ~int }](t T) { g() }", "func f[T interface{ ~int }](t T) {     }"},
		{"method", "func (r *T[K]) f() { g() }", "func (r *T[K]) f() {     }"},
		{"braces in literals", "func f() { g(\"}\", '}', `}`, '\\'', \"\\\"}\") /* } */ // }\n}\nvar x int", "func f() {" + strings.Repeat(" ", 43) + "\n}\nvar x int"},
		{"no body", "func f(a int) error\n\ntype T struct{ a int }", ""},
		{"type of a function", "type F func(a int) struct{ b int }\nvar x int", ""},
		{"function in a variable", "var f = func() int { return 1 }\nvar x int", ""},
		{"table of functions", "var f = [...]func() int{g, h}\nfunc g() int { return 1 }", "var f = [...]func() int{g, h}\nfunc g() int {          }"},
		{"after a comment", "// f is short.\n/* really */ func f() { g() }", "// f is short.\n/* really */ func f() {     }"},
		{"field", "type T struct { f func() }\nfunc g() {}", ""},
		{"never closed", "func f() { g()\nvar x int", ""},
		{"closed twice", "func f() { g() }}\nfunc h() { g() }", ""},
	} {
		if tt.want == "" {
			tt.want = tt.src
		}
		if got := string(withoutBodies([]byte(tt.src), none)); got != tt.want {
			t.Errorf("%s:\n%q instead of\n%q", tt.name, got, tt.want)
		}
	}
	kept := func(body []byte) bool { return bytes.Contains(body, []byte("interface")) }
	if got, want := string(withoutBodies([]byte("func f() { g() }\nfunc h() { type i interface{} }"), kept)), "func f() {     }\nfunc h() { type i interface{} }"; got != want {
		t.Errorf("%q instead of %q", got, want)
	}
}

// TestWithoutBodiesAgreesWithTheParser reads the standard library both ways.
func TestWithoutBodiesAgreesWithTheParser(t *testing.T) {
	root := os.Getenv("GOKAGE_SOURCES") // another directory to try
	if root == "" {
		goroot, err := exec.Command("go", "env", "GOROOT").Output()
		if err != nil {
			t.Fatal(err)
		}
		root = filepath.Join(strings.TrimSpace(string(goroot)), "src", "net")
	}
	files, blank := 0, 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		want, err := printed(src)
		if err != nil {
			return nil // no Go
		}
		files++
		short := withoutBodies(src, none)
		if len(short) != len(src) {
			t.Fatalf("%s has another length", path)
		}
		if got, err := printed(short); err != nil || got != want {
			t.Errorf("%s: other declarations, or %v", path, err)
		}
		if &short[0] != &src[0] {
			blank++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d files, %d with bodies", files, blank)
	if blank*2 < files {
		t.Errorf("only %d of %d files have become shorter", blank, files)
	}
}

// printed gives a file without the bodies and the comments, as the parser sees it.
func printed(src []byte) (string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.SkipObjectResolution)
	if err != nil {
		return "", err
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncDecl:
			if n.Body != nil {
				n.Body = &ast.BlockStmt{}
			}
		case *ast.FuncLit:
			n.Body = &ast.BlockStmt{}
		}
		return true
	})
	var out bytes.Buffer
	err = format.Node(&out, token.NewFileSet(), file)
	return out.String(), err
}
