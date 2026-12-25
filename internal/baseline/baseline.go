// Package baseline records findings in a file and hides them in later runs, so that existing
// code can adopt gokage and fail only on new findings.
package baseline

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"

	"github.com/PfauLabs/gokage/internal/diag"
)

const version = 1

type file struct {
	Version  int     `json:"version"`
	Findings []entry `json:"findings"`
}

type entry struct {
	Rule        string `json:"rule"`
	Key         string `json:"key"`
	Fingerprint string `json:"fingerprint"`
}

// Write records the findings in the file at path, sorted by rule and key.
func Write(path string, findings []*diag.Finding) error {
	f := file{Version: version, Findings: []entry{}}
	for _, x := range findings {
		f.Findings = append(f.Findings, entry{x.Rule.Name, x.Key, x.Fingerprint()})
	}
	slices.SortFunc(f.Findings, func(a, b entry) int {
		return cmp.Or(cmp.Compare(a.Rule, b.Rule), cmp.Compare(a.Key, b.Key))
	})
	f.Findings = slices.Compact(f.Findings)

	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(f); err != nil {
		return fmt.Errorf("cannot encode the baseline: %w", err)
	}
	if err := os.WriteFile(path, out.Bytes(), 0o644); err != nil {
		return fmt.Errorf("cannot write the baseline: %w", err)
	}
	return nil
}

var fingerprint = regexp.MustCompile(`^[0-9a-f]{16}$`)

// Read returns the fingerprints recorded in the file at path.
func Read(path string) (map[string]bool, error) {
	text, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read the baseline: %w", err)
	}
	f, err := parse(text)
	if err != nil {
		return nil, fmt.Errorf("%s is not a gokage baseline: %w", path, err)
	}
	if f.Version != version {
		return nil, fmt.Errorf("%s has baseline version %d, this gokage reads version %d", path, f.Version, version)
	}
	known := map[string]bool{}
	for _, e := range f.Findings {
		known[e.Fingerprint] = true
	}
	return known, nil
}

func parse(text []byte) (*file, error) {
	var f file
	dec := json.NewDecoder(bytes.NewReader(text))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("there is more after its end")
	}
	if f.Version == 0 || f.Findings == nil {
		return nil, errors.New("`version` or `findings` is missing")
	}
	for _, e := range f.Findings {
		if !fingerprint.MatchString(e.Fingerprint) {
			return nil, fmt.Errorf("`%s` is no fingerprint of 16 hexadecimal digits", e.Fingerprint)
		}
	}
	return &f, nil
}

// Hide removes the findings whose fingerprints are known from r and counts them.
func Hide(r *diag.Report, known map[string]bool) {
	before := len(r.Findings)
	r.Findings = slices.DeleteFunc(r.Findings, func(f *diag.Finding) bool { return known[f.Fingerprint()] })
	r.Baselined += before - len(r.Findings)
}
