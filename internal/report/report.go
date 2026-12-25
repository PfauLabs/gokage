// Package report renders a report as text, JSON or SARIF. The formats are korsai's.
package report

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"

	"github.com/PfauLabs/gokage/internal/diag"
)

// legitIf says when the finding is fine as it is and which comment to add then.
func legitIf(f *diag.Finding) string {
	return fmt.Sprintf("%s; then add `%s`", f.LegitIf, f.Rule.Suppression())
}

func writeJSON(w io.Writer, v any) error {
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	// Messages are full of `<`, `>` and `&`, and nobody puts them into HTML.
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return fmt.Errorf("cannot encode the report: %w", err)
	}
	_, err := w.Write(out.Bytes())
	return err
}
