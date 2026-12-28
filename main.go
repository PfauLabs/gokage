// Command gokage finds problems in Go code that only show when a whole module or workspace is
// looked at together.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"

	"github.com/PfauLabs/gokage/internal/baseline"
	"github.com/PfauLabs/gokage/internal/check"
	"github.com/PfauLabs/gokage/internal/cli"
	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/fix"
	"github.com/PfauLabs/gokage/internal/report"
	"github.com/PfauLabs/gokage/internal/revision"
)

// version is set by the release build.
var version = ""

const (
	exitClean    = 0
	exitFindings = 1
	exitFailed   = 2
)

func main() {
	code, err := run(os.Args[1:], os.Stdout, os.Stderr)
	if err != nil && !errors.Is(err, syscall.EPIPE) {
		fmt.Fprintf(os.Stderr, "gokage: %v\n", err)
		code = exitFailed
	}
	os.Exit(code)
}

func run(args []string, stdout, stderr io.Writer) (int, error) {
	opts, err := cli.Parse(args)
	if err != nil {
		return exitFailed, err
	}
	switch opts.Command {
	case cli.Help:
		_, err := io.WriteString(stdout, cli.Usage())
		return exitClean, err
	case cli.Version:
		_, err := fmt.Fprintf(stdout, "gokage %s\n", ownVersion())
		return exitClean, err
	case cli.Fix:
		return runFix(opts, stdout)
	case cli.Check:
	}
	var base *revision.Base
	if opts.Since != "" { // a wrong revision should not take a whole check to notice
		if base, err = revision.Find(opts.Dir, opts.Since); err != nil {
			return exitFailed, err
		}
	}
	r, err := check.Run(opts.Dir, opts.Rules, opts.Tags)
	if err != nil {
		return exitFailed, err
	}
	fmt.Fprintf(stderr, "gokage: checked %s\n", r.Config)
	if opts.WriteBaseline != "" {
		if err := baseline.Write(opts.WriteBaseline, r.Findings); err != nil {
			return exitFailed, err
		}
		fmt.Fprintf(stderr, "gokage: recorded %s in %s\n", diag.Counted(len(r.Findings), "finding"), filepath.ToSlash(opts.WriteBaseline))
		return exitClean, nil
	}
	if opts.Baseline != "" {
		known, err := baseline.Read(opts.Baseline)
		if err != nil {
			return exitFailed, err
		}
		r.Baselined = baseline.Hide(r, known)
	}
	if base != nil && len(r.Findings) > 0 {
		known, err := check.Known(base, r.Root, opts.Rules, opts.Tags)
		if err != nil {
			return exitFailed, fmt.Errorf("--since %s: %w", opts.Since, err)
		}
		r.Preexisting, r.Since = baseline.Hide(r, known), opts.Since
	}
	switch opts.Format {
	case cli.JSON:
		err = report.JSON(stdout, r, ownVersion())
	case cli.SARIF:
		err = report.SARIF(stdout, r, ownVersion())
	default:
		err = report.Text(stdout, r, opts.Color.Enabled())
	}
	if err != nil {
		return exitFailed, err
	}
	if len(r.Findings) > 0 {
		return exitFindings, nil
	}
	return exitClean, nil
}

func runFix(opts *cli.Options, stdout io.Writer) (int, error) {
	out, err := fix.Run(fix.Options{Dir: opts.Dir, Rules: opts.Rules, Tags: opts.Tags, DryRun: opts.DryRun, AllowDirty: opts.AllowDirty})
	if err != nil {
		return exitFailed, err
	}
	var b strings.Builder
	did := "fixed"
	if opts.DryRun {
		did = "would fix"
	}
	for _, f := range out.Fixed {
		fmt.Fprintf(&b, "%s[%s]: %s\n", did, f.Rule.Name, f.Message)
	}
	fmt.Fprintf(&b, "%s %s in %s\n", did, diag.Counted(len(out.Fixed), "finding"), diag.Counted(len(out.Files), "file"))
	if out.Failed > 0 {
		fmt.Fprintf(&b, "%s left alone, because the project would not compile\n", diag.Counted(out.Failed, "finding"))
	}
	if out.Left > 0 {
		fmt.Fprintf(&b, "%s left for a person; run `gokage check`\n", diag.Counted(out.Left, "finding"))
	}
	if _, err := io.WriteString(stdout, b.String()); err != nil {
		return exitFailed, err
	}
	return exitClean, nil
}

// ownVersion is the released version, or what `go install` recorded.
func ownVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return strings.TrimPrefix(info.Main.Version, "v")
	}
	return "devel"
}
