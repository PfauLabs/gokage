// Package port knows ports.
package port

import (
	"fmt"
	"math"
	"strings"
)

// Distance is in kilometres.
func Distance(a, b, c, d float64) float64 {
	h := math.Pow(math.Sin(radians(c-a)/2), 2) + math.Cos(radians(a))*math.Cos(radians(c))*math.Pow(math.Sin(radians(d-b)/2), 2)
	if h > 1 || h < 0 || math.IsNaN(h) {
		return math.Inf(1)
	}
	return 2 * 6371 * math.Asin(math.Sqrt(h))
}

func radians(x float64) float64 { return x * math.Pi / 180 }

// List asks for ports.
func List(run func(string) ([]string, error), limit int) ([]string, error) {
	rows, err := run("SELECT id, name, length, width, depth, owner, country FROM ports ORDER BY id")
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
