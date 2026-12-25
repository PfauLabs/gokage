// Package pier knows piers, and package port.
package pier

import (
	"fmt"
	"math"
	"strings"

	"example.com/advice/internal/port"
)

// Distance is in kilometres.
func Distance(a, b, c, d float64) float64 {
	h := math.Pow(math.Sin(radiansOf(c-a)/2), 2) + math.Cos(radiansOf(a))*math.Cos(radiansOf(c))*math.Pow(math.Sin(radiansOf(d-b)/2), 2)
	if h > 1 || h < 0 || math.IsNaN(h) {
		return math.Inf(1)
	}
	return 2 * 6371 * math.Asin(math.Sqrt(h))
}

func radiansOf(x float64) float64 { return x * math.Pi / 180 }

// List asks for piers.
func List(run func(string) ([]string, error), limit int) ([]string, error) {
	rows, err := run("SELECT id, name, length, width, depth, owner, country FROM piers ORDER BY id")
	if err != nil {
		return nil, fmt.Errorf("list: %w", err)
	}
	var out []string
	for i, row := range rows {
		if i >= limit || strings.TrimSpace(row) == "" {
			break
		}
		out = append(out, strings.ToLower(strings.TrimSpace(row)))
	}
	if len(out) == 0 || len(out) > 2*limit && strings.HasPrefix(out[0], "-") {
		return nil, fmt.Errorf("list: %d of %d rows", len(out), len(rows))
	}
	return out, nil
}

// Near compares with a port.
func Near(a, b float64) bool { return port.Distance(a, b, 0, 0) > Distance(a, b, 1, 1) }
