package extract

import (
	"slices"
	"testing"
)

func TestNamesInQueries(t *testing.T) {
	for _, c := range []struct {
		query string
		names func(string) []string
		want  []string
	}{
		{"SELECT id, u.name, count(*), max(x, 1) AS top, \"group\" FROM users u", selected, []string{"id", "name", "", "top", "group"}},
		{"\n\tselect distinct a,\n\t\tb as c\n\tfrom t", selected, []string{"a", "c"}},
		{"INSERT INTO t (a) VALUES ($1) RETURNING id, name", selected, []string{"id", "name"}},
		{"SELECT 1", selected, nil},
		{"INSERT INTO t (a, `b`, c) VALUES (?, ?, now())", placeholders, []string{"a", "b"}},
		{"INSERT INTO t (a, b, c) VALUES ($2, lower($1), $3) ON CONFLICT (a) DO UPDATE SET c = $4", placeholders, []string{"", "a", "c", "c"}},
		{"INSERT INTO t (a, b) VALUES (?, ?), (?, ?)", placeholders, []string{"a", "b", "", ""}},
		{"UPDATE t SET a = ?, b=? WHERE t.id = ? AND name LIKE ? LIMIT ?", placeholders, []string{"a", "b", "id", "name", ""}},
		{"DELETE FROM t WHERE \"a\" >= $1 AND b IN ($2)", placeholders, []string{"a", ""}},
	} {
		if got := c.names(c.query); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.query, got, c.want)
		}
	}
}

func TestNamesBesideVerbs(t *testing.T) {
	for format, want := range map[string][]string{
		"host=%s port: %d":           {"host", "port"},
		"user %q in '%s' of size %v": {"user", "in", "size"},
		"%s:%s (id %5.2f)":           {"", "", "id"},
	} {
		var got []string
		for _, m := range verb.FindAllStringSubmatch(format, -1) {
			got = append(got, m[1])
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", format, got, want)
		}
	}
}
