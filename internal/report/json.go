package report

import (
	"io"

	"github.com/PfauLabs/gokage/internal/diag"
)

// schemaVersion is raised when a field of the JSON output changes its meaning or goes away.
// It counts together with korsai's.
const schemaVersion = 2

type jsonReport struct {
	SchemaVersion int           `json:"schema_version"`
	Tool          jsonTool      `json:"tool"`
	Count         int           `json:"count"`
	Suppressed    int           `json:"suppressed"`
	Baselined     int           `json:"baselined"`
	Preexisting   int           `json:"preexisting"`
	Findings      []jsonFinding `json:"findings"`
	Notes         []jsonNote    `json:"notes"`
}

type jsonTool struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type jsonFinding struct {
	Rule        string        `json:"rule"`
	Severity    string        `json:"severity"`
	Profile     string        `json:"profile"`
	Category    string        `json:"category"`
	Fingerprint string        `json:"fingerprint"`
	Message     string        `json:"message"`
	Location    *jsonLocation `json:"location"`
	Evidence    []string      `json:"evidence"`
	Fix         string        `json:"fix"`
	LegitIf     string        `json:"legit_if"`
	Suppress    string        `json:"suppress"`
	DocsURL     string        `json:"docs_url"`
}

type jsonNote struct {
	Message  string        `json:"message"`
	Location *jsonLocation `json:"location"`
}

type jsonLocation struct {
	File      string `json:"file"`
	Line      int    `json:"line"`
	Column    int    `json:"column"`
	EndLine   int    `json:"end_line"`
	EndColumn int    `json:"end_column"`
}

// JSON writes the findings and notes in the order they have in r.
func JSON(w io.Writer, r *diag.Report, version string) error {
	out := jsonReport{
		SchemaVersion: schemaVersion,
		Tool:          jsonTool{Name: "gokage", Version: version},
		Count:         len(r.Findings),
		Suppressed:    r.Suppressed,
		Baselined:     r.Baselined,
		Preexisting:   r.Preexisting,
		// Not nil: an empty list is `[]`, never `null`.
		Findings: []jsonFinding{},
		Notes:    []jsonNote{},
	}
	for _, f := range r.Findings {
		out.Findings = append(out.Findings, jsonFinding{
			Rule:        f.Rule.Name,
			Severity:    string(f.Rule.Profile.Severity()),
			Profile:     string(f.Rule.Profile),
			Category:    f.Rule.Category,
			Fingerprint: f.Fingerprint(),
			Message:     f.Message,
			Location:    location(f.At),
			Evidence:    append([]string{}, f.Evidence...),
			Fix:         f.Fix,
			LegitIf:     legitIf(f),
			Suppress:    f.Suppression(),
			DocsURL:     f.Rule.Docs(),
		})
	}
	for _, n := range r.Notes {
		out.Notes = append(out.Notes, jsonNote{Message: n.Message, Location: location(n.At)})
	}
	return writeJSON(w, out)
}

func location(at diag.Location) *jsonLocation {
	if at.File == "" {
		return nil
	}
	return &jsonLocation{at.File, at.Line, at.Column, at.EndLine, at.EndColumn}
}
