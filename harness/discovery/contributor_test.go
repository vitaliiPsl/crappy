package discovery_test

import (
	"slices"
	"testing"

	"github.com/vitaliiPsl/crappy-adk/kit"
	"github.com/vitaliiPsl/crappy-adk/kittest"
	"github.com/vitaliiPsl/crappy-adk/x/toolset"

	"github.com/vitaliipsl/crappy/harness/agent"
	"github.com/vitaliipsl/crappy/harness/discovery"
)

func TestContributorDefersOnlyMarkedTools(t *testing.T) {
	t.Parallel()

	var (
		local    kit.Tool = kittest.NewTool(t, "mcp__local__status", "")
		deferred          = discovery.Defer(kittest.NewTool(t, "lookup", ""))
	)

	contribution, err := discovery.NewContributor().Contribute(t.Context(), agent.BuildContext{ToolSet: toolset.New()})
	if err != nil {
		t.Fatal(err)
	}

	set := contribution.ToolSet
	if err := set.Register(local, deferred); err != nil {
		t.Fatal(err)
	}

	if err := set.Register(contribution.Tools...); err != nil {
		t.Fatal(err)
	}

	visible := set.Tools()
	if !slices.Contains(visible, local) || slices.Contains(visible, deferred) {
		t.Fatalf("initial tools = %v", visible)
	}

	load, ok := set.Lookup(discovery.LoadToolName)
	if !ok {
		t.Fatal("missing load tool")
	}

	call := kit.NewToolCall("load", discovery.LoadToolName, map[string]any{"names": []any{"lookup"}})
	if _, err := load.Execute(kit.NewRunContext(t.Context()), call); err != nil {
		t.Fatal(err)
	}

	if !slices.Contains(set.Tools(), deferred) {
		t.Fatal("loading did not expose lookup")
	}
}
