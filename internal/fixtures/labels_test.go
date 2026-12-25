package fixtures

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/PfauLabs/gokage/internal/rule"
)

const (
	minLabels    = 30
	minHeldOut   = 10
	minPrecision = 80 // percent
)

// tally counts the findings of a rule that somebody judged.
type tally struct{ right, wrong int }

func (c tally) judged() int { return c.right + c.wrong }

func (c tally) precise() bool {
	return 100*c.right >= minPrecision*c.judged()
}

// missing says what keeps a rule in the experimental profile, "" if nothing does.
func missing(all, heldOut tally) string {
	switch {
	case all.judged() < minLabels || heldOut.judged() < minHeldOut:
		return fmt.Sprintf("%d labelled findings, %d of them held out; it takes %d and %d",
			all.judged(), heldOut.judged(), minLabels, minHeldOut)
	case !all.precise() || !heldOut.precise():
		return fmt.Sprintf("%d of %d findings are right, %d of %d held-out ones; it takes %d%% of both",
			all.right, all.judged(), heldOut.right, heldOut.judged(), minPrecision)
	}
	return ""
}

// TestLabels keeps rules experimental until the labels in scripts/corpus show that they are precise.
func TestLabels(t *testing.T) {
	known := map[string]bool{}
	for _, row := range corpusTable(t, "manifest.tsv") {
		known[row["name"]] = true
	}
	all, heldOut := map[string]tally{}, map[string]tally{}
	seen := map[string]bool{}
	builds := map[string]string{}
	for _, row := range slices.Concat(corpusTable(t, "labels.tsv"), corpusTable(t, "labels-heldout.tsv")) {
		name, repo := row["rule"], row["repo"]
		build, held := row["build"]
		if held && builds[name] != "" && builds[name] != build {
			t.Errorf("%s has held-out labels of two builds; keep those of the last check", name)
		}
		builds[name] = build
		if _, err := rule.ByName(name); err != nil || !known[repo] || row["note"] == "" {
			t.Errorf("bad label: %v", row)
		}
		if id := repo + " " + row["fingerprint"]; seen[id] {
			t.Errorf("two labels for %s", id)
		} else {
			seen[id] = true
		}
		var c tally
		switch row["label"] {
		case "TP":
			c.right = 1
		case "FP":
			c.wrong = 1
		case "unsure":
		default:
			t.Errorf("bad label: %v", row)
		}
		all[name] = tally{all[name].right + c.right, all[name].wrong + c.wrong}
		if held {
			heldOut[name] = tally{heldOut[name].right + c.right, heldOut[name].wrong + c.wrong}
		}
	}
	for _, r := range rule.All {
		if r.Profile == rule.Experimental {
			continue
		}
		if m := missing(all[r.Name], heldOut[r.Name]); m != "" {
			t.Errorf("%s cannot be in profile %s: %s", r.Name, r.Profile, m)
		}
	}
}

// Every rule may be experimental, and then TestLabels would pass even if the bar were broken.
func TestLabelBar(t *testing.T) {
	for _, c := range []struct {
		name         string
		all, heldOut tally
		ok           bool
	}{
		{"enough of both", tally{24, 6}, tally{8, 2}, true},
		{"no labels", tally{}, tally{}, false},
		{"too few labels", tally{29, 0}, tally{10, 0}, false},
		{"too few held out", tally{40, 0}, tally{9, 0}, false},
		{"imprecise in total", tally{23, 7}, tally{10, 0}, false},
		{"imprecise on held-out code", tally{90, 3}, tally{7, 3}, false},
	} {
		if m := missing(c.all, c.heldOut); (m == "") != c.ok {
			t.Errorf("%s: got %q", c.name, m)
		}
	}
}

// corpusTable reads a table of scripts/corpus as one map for each row.
func corpusTable(t *testing.T, name string) []map[string]string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join("..", "..", "scripts", "corpus", name))
	if err != nil {
		t.Fatal(err)
	}
	r := csv.NewReader(strings.NewReader(strings.ReplaceAll(string(text), `"`, `'`))) // quotes mean nothing here
	r.Comma = '\t'
	rows, err := r.ReadAll() // checks that all rows have as many fields as the header
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var out []map[string]string
	for _, row := range rows[1:] {
		fields := map[string]string{}
		for i, column := range rows[0] {
			fields[column] = row[i]
		}
		out = append(out, fields)
	}
	return out
}
