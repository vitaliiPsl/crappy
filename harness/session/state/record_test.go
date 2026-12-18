package state_test

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/vitaliipsl/crappy/harness/session/state"
)

func TestNewRecordSnapshotsInitialValues(t *testing.T) {
	t.Parallel()

	input := []string{"original"}

	record, err := state.NewRecord(map[string]any{"paths": input, "empty": nil})
	if err != nil {
		t.Fatal(err)
	}

	input[0] = "changed"

	if record.ID == "" || record.CreatedAt.IsZero() || record.CreatedAt.Location() != time.UTC || record.UpdatedAt != record.CreatedAt {
		t.Fatalf("initial record = %+v", record)
	}

	if string(record.Values["paths"]) != `["original"]` || string(record.Values["empty"]) != "null" {
		t.Fatalf("initial values = %s", record.Values)
	}
}

func TestNewRecordRejectsInvalidValues(t *testing.T) {
	t.Parallel()

	record, err := state.NewRecord(map[string]any{"invalid": make(chan int)})

	var unsupported *json.UnsupportedTypeError
	if !errors.As(err, &unsupported) || record.ID != "" || record.Values != nil {
		t.Fatalf("invalid record = %+v, %v", record, err)
	}
}
