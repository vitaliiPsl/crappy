package authorization_test

import (
	"testing"

	"github.com/vitaliipsl/crappy/internal/authorization"
)

func TestPolicyDecide(t *testing.T) {
	t.Parallel()

	policy := authorization.Policy{
		Default: authorization.Deny,
		Tools: map[string]authorization.Decision{
			"bash":              authorization.Review,
			"schedule_create":   authorization.Ask,
			"mcp__work__search": authorization.Allow,
		},
	}

	for name, want := range map[string]authorization.Decision{
		"bash":                  authorization.Review,
		"schedule_create":       authorization.Ask,
		"mcp__work__search":     authorization.Allow,
		"mcp__work__Search":     authorization.Deny,
		"mcp__other__search":    authorization.Deny,
		"mcp__work__search_all": authorization.Deny,
	} {
		if got := policy.Decide(name); got != want {
			t.Errorf("Decide(%q) = %q, want %q", name, got, want)
		}
	}
}
