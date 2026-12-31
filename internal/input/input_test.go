package input_test

import (
	"maps"
	"testing"

	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/harness/execution"
	"github.com/vitaliipsl/crappy/internal/input"
)

func TestOriginComesFromTheSender(t *testing.T) {
	t.Parallel()

	for _, request := range []execution.Request{
		input.Scheduled("schedule-1", "Scheduled request schedule-1, due today. Check CI."),
		input.JobCompletion("job-1", "Background job job-1 (bash) is completed."),
	} {
		automated := request.Input.(kit.Message)
		copied := input.User(automated.Content...).Input.(kit.Message)

		if !maps.Equal(copied.Metadata, map[string]string{"origin": "user"}) {
			t.Fatalf("copied message inherited automation metadata: %v", copied.Metadata)
		}
	}
}
