package agent_test

import (
	"errors"
	"testing"

	"github.com/vitaliiPsl/crappy-adk/kit"
	"github.com/vitaliiPsl/crappy-adk/kittest"

	"github.com/vitaliipsl/crappy/harness/agent"
)

func TestToolSetAppliesFirstMiddlewareOutermost(t *testing.T) {
	t.Parallel()

	original := kittest.NewTool(t, "read", "original")
	inner := kittest.NewTool(t, "read", "inner")
	outer := kittest.NewTool(t, "read", "outer")

	tools := agent.NewToolSet(agent.BuildContext{},
		func(_ agent.BuildContext, tool kit.Tool) (kit.Tool, error) {
			if tool != inner {
				t.Fatal("outer middleware did not receive the inner tool")
			}

			return outer, nil
		},
		func(_ agent.BuildContext, tool kit.Tool) (kit.Tool, error) {
			if tool != original {
				t.Fatal("inner middleware did not receive the original tool")
			}

			return inner, nil
		},
	)

	if err := tools.Register(original); err != nil {
		t.Fatal(err)
	}

	if got, ok := tools.Lookup("read"); !ok || got != outer {
		t.Fatal("lookup did not return the fully wrapped tool")
	}

	if got := tools.Tools(); len(got) != 1 || got[0] != outer {
		t.Fatal("tool list and lookup disagree")
	}
}

func TestToolSetRejectsEntireBatchWhenMiddlewareFails(t *testing.T) {
	t.Parallel()

	failure := errors.New("cannot wrap tool")
	first := kittest.NewTool(t, "read", "")
	second := kittest.NewTool(t, "write", "")
	tools := agent.NewToolSet(agent.BuildContext{}, func(_ agent.BuildContext, tool kit.Tool) (kit.Tool, error) {
		if tool == second {
			return nil, failure
		}

		return tool, nil
	})

	if err := tools.Register(first, second); !errors.Is(err, failure) {
		t.Fatalf("Register() = %v, want middleware failure", err)
	}

	if got := tools.Tools(); len(got) != 0 {
		t.Fatalf("partially registered tools = %v", got)
	}
}
