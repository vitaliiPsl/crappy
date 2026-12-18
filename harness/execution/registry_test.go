package execution_test

import (
	"context"
	"errors"
	"testing"

	"github.com/vitaliipsl/crappy/harness/execution"
)

func TestRegistryResolvesCurrentExecutor(t *testing.T) {
	t.Parallel()

	registry := execution.NewRegistry()
	if executor, err := registry.Resolve("work"); err == nil || executor != nil {
		t.Fatal("resolved an unregistered executor")
	}

	for _, result := range []error{nil, errors.New("replaced")} {
		registry.Register("work", execution.Func(func(context.Context, execution.ExecuteParams) error {
			return result
		}))

		executor, err := registry.Resolve("work")
		if err != nil {
			t.Fatal(err)
		}

		if err := executor.Execute(t.Context(), execution.ExecuteParams{}); !errors.Is(err, result) {
			t.Fatalf("registered executor returned %v, want %v", err, result)
		}
	}
}
