package rules

import (
	"testing"

	"github.com/PfauLabs/gokage/internal/rule"
)

func TestEveryRuleHasACheck(t *testing.T) {
	for _, r := range rule.All {
		if checks[r] == nil {
			t.Errorf("%s has no check", r.Name)
		}
	}
	if len(checks) != len(rule.All) {
		t.Errorf("%d checks for %d rules", len(checks), len(rule.All))
	}
}
