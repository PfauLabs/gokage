package load

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/version"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// goEnv is what the go command says about its configuration in a directory.
type goEnv struct {
	GOVERSION, GOMOD, GOWORK, GOFLAGS string
	GOOS, GOARCH, GOEXPERIMENT        string
	Cgo                               string `json:"CGO_ENABLED"`
	GOROOT, GOMODCACHE                string
}

// tool runs the go command in one directory with one set of settings.
type tool struct {
	dir   string
	env   []string
	flags []string
}

func (t *tool) command(args ...string) *exec.Cmd {
	cmd := exec.Command("go", args...)
	cmd.Dir = t.dir
	cmd.Env = append(os.Environ(), t.env...)
	return cmd
}

func (t *tool) output(args ...string) ([]byte, error) {
	cmd := t.command(args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if errors.Is(err, exec.ErrNotFound) {
		return nil, errors.New("gokage needs the `go` command, and there is none on PATH; install Go from https://go.dev/dl/")
	}
	if err != nil {
		return nil, fmt.Errorf("go %s: %s", args[0], strings.TrimSpace(cmpOr(stderr.String(), err.Error())))
	}
	return out, nil
}

func cmpOr(a, b string) string {
	if strings.TrimSpace(a) == "" {
		return b
	}
	return a
}

func readEnv(t *tool) (goEnv, error) {
	var env goEnv
	out, err := t.output("env", "-json", "GOVERSION", "GOMOD", "GOWORK", "GOFLAGS", "GOOS", "GOARCH", "CGO_ENABLED",
		"GOEXPERIMENT", "GOROOT", "GOMODCACHE")
	if err != nil {
		return env, err
	}
	if err := json.Unmarshal(out, &env); err != nil {
		return env, fmt.Errorf("go env: %w", err)
	}
	return env, nil
}

// checkVersion refuses a go command that is newer than the go/types in this binary, which
// could not read the code of its standard library.
func checkVersion(goVersion string) error {
	own, theirs := version.Lang(runtime.Version()), version.Lang(goVersion)
	if own == "" || theirs == "" || version.Compare(theirs, own) <= 0 {
		return nil
	}
	return fmt.Errorf("this gokage was built with %s, but the project uses %s\n"+
		"  update gokage, or build it with the newer Go: go install github.com/PfauLabs/gokage@latest\n"+
		"  if go.mod allows it, an older toolchain works too: GOTOOLCHAIN=%s.0 gokage check", runtime.Version(), goVersion, own)
}

// listed is a package as `go list` describes it.
type listed struct {
	ImportPath, Name, Dir, ForTest    string
	Standard, DepOnly                 bool
	GoFiles, CgoFiles, SFiles, HFiles []string
	IgnoredGoFiles, IgnoredOtherFiles []string
	Imports                           []string
	ImportMap                         map[string]string
	Module                            *listedModule
	Error                             *listedError
	DepsErrors                        []*listedError
}

type listedModule struct {
	Path, Version, GoVersion, Dir string
	Main                          bool
	Replace                       *listedModule
}

type listedError struct {
	Pos, Err    string
	ImportStack []string
}

const listFields = "ImportPath,Name,Dir,ForTest,Standard,DepOnly,GoFiles,CgoFiles,SFiles,HFiles," +
	"IgnoredGoFiles,IgnoredOtherFiles,Imports,ImportMap,Module,Error,DepsErrors"

// list describes the packages of the main modules, their tests and all they import.
// Nothing is compiled.
func (t *tool) list(pattern string) ([]*listed, error) {
	cmd := t.command(slices.Concat([]string{"list", "-e", "-deps", "-test", "-json=" + listFields}, t.flags, []string{pattern})...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("go list: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("go list: %w", err)
	}
	var pkgs []*listed
	dec := json.NewDecoder(bufio.NewReaderSize(out, 1<<20))
	for {
		p := new(listed)
		if err := dec.Decode(p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			_ = cmd.Wait() // the broken output is the error to report
			return nil, fmt.Errorf("go list: %w: %s", err, stderr.String())
		}
		if len(p.GoFiles) == 1 && filepath.IsAbs(p.GoFiles[0]) && strings.HasSuffix(p.ImportPath, ".test") {
			// The main function of a test binary. It is in the build cache, which loses files at any
			// time, and says nothing about the project.
			p.GoFiles = nil
		}
		pkgs = append(pkgs, p)
	}
	if err := cmd.Wait(); err != nil {
		return nil, fmt.Errorf("go list: %s", strings.TrimSpace(cmpOr(stderr.String(), err.Error())))
	}
	return pkgs, nil
}

// own tells whether the package belongs to a main module.
func (p *listed) own() bool { return !p.Standard && p.Module != nil && p.Module.Main }

// path is the import path without the variant that `go list` adds: "p [p.test]" is "p".
func (p *listed) path() string {
	path, _, _ := strings.Cut(p.ImportPath, " ")
	return path
}

// files lists the absolute names of the Go files, those with cgo included: the type checker
// takes them as they are written.
func (p *listed) files() []string {
	out := make([]string, 0, len(p.GoFiles)+len(p.CgoFiles))
	for _, name := range slices.Concat(p.GoFiles, p.CgoFiles) {
		if !filepath.IsAbs(name) {
			name = filepath.Join(p.Dir, name)
		}
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

// language is the Go version the package is written for.
func (p *listed) language() string {
	switch {
	case p.Standard:
		return ""
	case p.Module == nil || p.Module.GoVersion == "":
		return "go1.16" // what the go command assumes
	default:
		return "go" + p.Module.GoVersion
	}
}

// units picks the packages to extract facts from: each package once, with its in-package
// tests when it has any, and each external test package.
func units(pkgs []*listed) []*listed {
	tested := map[string]bool{}
	for _, p := range pkgs {
		if p.ForTest != "" && p.path() == p.ForTest {
			tested[p.ForTest] = true
		}
	}
	var out []*listed
	for _, p := range pkgs {
		switch {
		case !p.own():
		case p.ForTest == "" && tested[p.ImportPath]:
		case p.ForTest != "" && p.path() != p.ForTest && p.path() != p.ForTest+"_test":
			// Recompiled only because it imports the package under test.
		case len(p.GoFiles)+len(p.CgoFiles) == 0:
		default:
			out = append(out, p)
		}
	}
	return out
}
