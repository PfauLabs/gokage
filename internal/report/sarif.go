package report

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/rule"
)

type sarifLog struct {
	Schema  string     `json:"$schema"`
	Version string     `json:"version"`
	Runs    []sarifRun `json:"runs"`
}

type sarifRun struct {
	Tool       sarifTool     `json:"tool"`
	Results    []sarifResult `json:"results"`
	ColumnKind string        `json:"columnKind"`
}

type sarifTool struct {
	Driver sarifDriver `json:"driver"`
}

type sarifDriver struct {
	Name            string      `json:"name"`
	Version         string      `json:"version"`
	SemanticVersion string      `json:"semanticVersion"`
	InformationURI  string      `json:"informationUri"`
	Rules           []sarifRule `json:"rules"`
}

type sarifRule struct {
	ID                   string          `json:"id"`
	Name                 string          `json:"name"`
	ShortDescription     sarifText       `json:"shortDescription"`
	FullDescription      sarifText       `json:"fullDescription"`
	Help                 sarifText       `json:"help"`
	HelpURI              string          `json:"helpUri"`
	DefaultConfiguration sarifConfig     `json:"defaultConfiguration"`
	Properties           sarifProperties `json:"properties"`
}

type sarifText struct {
	Text string `json:"text"`
}

type sarifConfig struct {
	Level string `json:"level"`
}

type sarifProperties struct {
	Tags []string `json:"tags"`
}

type sarifResult struct {
	RuleID              string            `json:"ruleId"`
	RuleIndex           int               `json:"ruleIndex"`
	Level               string            `json:"level"`
	Message             sarifText         `json:"message"`
	Locations           []sarifLocation   `json:"locations"`
	PartialFingerprints sarifFingerprints `json:"partialFingerprints"`
}

type sarifLocation struct {
	PhysicalLocation sarifPhysicalLocation `json:"physicalLocation"`
}

type sarifPhysicalLocation struct {
	ArtifactLocation sarifArtifact `json:"artifactLocation"`
	Region           sarifRegion   `json:"region"`
}

type sarifArtifact struct {
	URI       string `json:"uri"`
	URIBaseID string `json:"uriBaseId"`
}

type sarifRegion struct {
	StartLine   int `json:"startLine"`
	StartColumn int `json:"startColumn"`
	EndLine     int `json:"endLine"`
	EndColumn   int `json:"endColumn"`
}

type sarifFingerprints struct {
	V1 string `json:"gokage/v1"`
}

// SARIF writes SARIF 2.1.0 for GitHub code scanning, with the findings in the order they have
// in r. Code scanning needs a place for each, so one without a location points at the module
// or workspace file.
func SARIF(w io.Writer, r *diag.Report, version string) error {
	run := sarifRun{
		Tool: sarifTool{sarifDriver{
			Name:            "gokage",
			Version:         version,
			SemanticVersion: strings.TrimPrefix(version, "v"),
			InformationURI:  "https://github.com/PfauLabs/gokage",
		}},
		Results:    []sarifResult{},
		ColumnKind: "unicodeCodePoints",
	}
	for _, x := range rule.All {
		run.Tool.Driver.Rules = append(run.Tool.Driver.Rules, sarifRule{
			ID:                   x.Name,
			Name:                 x.Name,
			ShortDescription:     sarifText{x.Summary},
			FullDescription:      sarifText{x.Summary},
			Help:                 sarifText{strings.ToUpper(x.Help[:1]) + x.Help[1:] + ". Suppress with `" + x.Suppression() + "`."},
			HelpURI:              x.Docs(),
			DefaultConfiguration: sarifConfig{string(x.Profile.Severity())},
			Properties:           sarifProperties{[]string{x.Category, string(x.Profile)}},
		})
	}
	for _, f := range r.Findings {
		at := f.At
		if at.File == "" {
			at = diag.Location{File: rootFile(r.Root), Line: 1, Column: 1, EndLine: 1, EndColumn: 2}
		}
		var text strings.Builder
		text.WriteString(f.Message)
		for _, e := range f.Evidence {
			text.WriteString("\nevidence: " + e)
		}
		text.WriteString("\nfix: " + f.Fix + "\nlegit if: " + legitIf(f))
		run.Results = append(run.Results, sarifResult{
			RuleID:    f.Rule.Name,
			RuleIndex: slices.Index(rule.All, f.Rule),
			Level:     string(f.Rule.Profile.Severity()),
			Message:   sarifText{text.String()},
			Locations: []sarifLocation{{sarifPhysicalLocation{
				ArtifactLocation: sarifArtifact{URI: at.File, URIBaseID: "%SRCROOT%"},
				Region:           sarifRegion{at.Line, at.Column, at.EndLine, at.EndColumn},
			}}},
			PartialFingerprints: sarifFingerprints{f.Fingerprint()},
		})
	}
	return writeJSON(w, sarifLog{
		Schema:  "https://json.schemastore.org/sarif-2.1.0.json",
		Version: "2.1.0",
		Runs:    []sarifRun{run},
	})
}

// rootFile is go.work for a workspace and go.mod for a module.
func rootFile(root string) string {
	if _, err := os.Stat(filepath.Join(root, "go.work")); err == nil {
		return "go.work"
	}
	return "go.mod"
}
