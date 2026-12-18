package execution_test

import (
	"testing"

	"github.com/vitaliipsl/crappy/harness/execution"
)

func TestTerminalStatus(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		status   execution.Status
		terminal bool
	}{
		{execution.Queued, false},
		{execution.Running, false},
		{execution.Interrupted, false},
		{execution.Completed, true},
		{execution.Failed, true},
		{execution.Cancelled, true},
	} {
		if got := test.status.Terminal(); got != test.terminal {
			t.Errorf("%s.Terminal() = %t, want %t", test.status, got, test.terminal)
		}
	}
}
