package csvout

import "strings"

// banner is one statement on many lines, which is a line all the same.
func banner(name string) string {
	return strings.Join(
		[]string{
			strings.Repeat("=", len(name)),
			strings.ToUpper(strings.TrimSpace(name)),
			strings.Repeat("=", len(name)),
		},
		"\n",
	)
}

func init() { println(banner("a")) }
