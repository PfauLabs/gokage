package baseline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PfauLabs/gokage/internal/diag"
	"github.com/PfauLabs/gokage/internal/rule"
)

func TestRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "baseline.json")
	b := &diag.Finding{Rule: rule.UnwiredCode, Key: "m.B[<-chan T]", At: diag.Location{File: "a.go", Line: 3}}
	a := &diag.Finding{Rule: rule.UnwiredCode, Key: "m.A"}
	s := &diag.Finding{Rule: rule.SilentError, Key: "m.Z"}
	if err := Write(path, []*diag.Finding{b, a, s, a}); err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	entry := func(f *diag.Finding) string {
		return "    {\n      \"rule\": \"" + f.Rule.Name + "\",\n      \"key\": \"" + f.Key +
			"\",\n      \"fingerprint\": \"" + f.Fingerprint() + "\"\n    }"
	}
	want := "{\n  \"version\": 1,\n  \"findings\": [\n" + entry(s) + ",\n" + entry(a) + ",\n" + entry(b) + "\n  ]\n}\n"
	if string(text) != want {
		t.Errorf("got:\n%s\nwant:\n%s", text, want)
	}

	known, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	moved := &diag.Finding{Rule: b.Rule, Key: b.Key, At: diag.Location{File: "b.go", Line: 90}}
	fresh := &diag.Finding{Rule: rule.SilentError, Key: "m.A"}
	r := &diag.Report{Findings: []*diag.Finding{moved, fresh, a}}
	Hide(r, known)
	if len(r.Findings) != 1 || r.Findings[0] != fresh || r.Baselined != 2 {
		t.Errorf("left %v, baselined %d", r.Findings, r.Baselined)
	}
}

func TestEmptyRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "baseline.json")
	if err := Write(path, nil); err != nil {
		t.Fatal(err)
	}
	if known, err := Read(path); err != nil || len(known) != 0 {
		t.Errorf("got %v, %v", known, err)
	}
}

func TestReadRejects(t *testing.T) {
	tests := []struct{ name, text, want string }{
		{"no JSON", "hello", "is not a gokage baseline"},
		{"other JSON", `{"findings": [], "tool": "x"}`, "is not a gokage baseline"},
		{"empty object", `{}`, "is missing"},
		{"no findings", `{"version": 1}`, "is missing"},
		{"two documents", `{"version": 1, "findings": []} {}`, "more after its end"},
		{"other version", `{"version": 9, "findings": []}`, "has baseline version 9, this gokage reads version 1"},
		{"bad fingerprint", `{"version": 1, "findings": [{"rule": "a", "key": "b", "fingerprint": "xyz"}]}`, "`xyz` is no fingerprint"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "baseline.json")
			if err := os.WriteFile(path, []byte(tt.text), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := Read(path); err == nil || !strings.Contains(err.Error(), tt.want) || !strings.Contains(err.Error(), path) {
				t.Errorf("got %v, want %q", err, tt.want)
			}
		})
	}
	if _, err := Read(filepath.Join(t.TempDir(), "gone.json")); err == nil {
		t.Error("a missing file is no error")
	}
}
