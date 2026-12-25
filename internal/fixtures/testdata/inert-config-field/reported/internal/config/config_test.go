package config

import "testing"

func TestDefaults(t *testing.T) {
	c := Config{Retries: 1}
	if c.Retries != 1 || c.Limits.Burst != 0 {
		t.Fail()
	}
	if c.Limits.Burst > 0 {
		t.Fail()
	}
}
