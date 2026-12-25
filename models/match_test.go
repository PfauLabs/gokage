package models

import "testing"

func TestMatch(t *testing.T) {
	for _, c := range []struct {
		pattern, name string
		want          bool
	}{
		{"net/http.Get", "net/http.Get", true},
		{"net/http.Get", "net/http.GetX", false},
		{"net.Dial*", "net.DialTimeout", true},
		{"net.Dial*", "example.com/net.Dial", false},
		{"(*net/http.Client).Post*", "(*net/http.Client).PostForm", true},
		{"(*net/http.Client).Post*", "(net/http.Client).PostForm", false},
		{"(*database/sql.*).Query*", "(*database/sql.DB).QueryRow", true},
		{"(*database/sql.*).Query*", "(*database/sql.DB).Exec", false},
		{"(*a.T).*Exec*", "(*a.T).MustExecContext", true},
		{"a.*b", "a.bb", true},
		{"a.*bc", "a.b", false},
	} {
		if got := Match([]string{c.pattern}, c.name); got != c.want {
			t.Errorf("Match(%q, %q) = %v", c.pattern, c.name, got)
		}
	}
}
