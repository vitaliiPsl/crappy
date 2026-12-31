package input_test

import (
	"maps"
	"testing"

	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/internal/input"
)

func TestOriginComesFromTheSender(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		origin string
		text   string
	}{
		{"schedule", "Scheduled request schedule-1, due today. Check CI."},
		{"background", "Background job job-1 (bash) is completed."},
	} {
		request := input.Automated(test.text, map[string]string{"origin": test.origin})
		automated := request.Input.(kit.Message)
		copied := input.User(automated.Content...).Input.(kit.Message)

		if !maps.Equal(copied.Metadata, map[string]string{"origin": "user"}) {
			t.Fatalf("copied message inherited automation metadata: %v", copied.Metadata)
		}
	}
}

func TestAutomatedOmitsUnknownMetadata(t *testing.T) {
	t.Parallel()

	request := input.Automated("Check CI.", map[string]string{
		"origin":              "schedule",
		"created_by":          "",
		"source_execution_id": "",
	})
	message := request.Input.(kit.Message)

	if !maps.Equal(message.Metadata, map[string]string{"origin": "schedule"}) {
		t.Fatalf("automated metadata = %v", message.Metadata)
	}
}
