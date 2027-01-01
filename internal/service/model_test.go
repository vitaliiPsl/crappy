package service

import (
	"encoding/json"
	"testing"

	"github.com/vitaliipsl/crappy/internal/config"
)

func TestGetModelReturnsSerializableSelectionWithoutASession(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	model := NewModel(config.Config{
		Identity:   "Private identity",
		ProviderID: "provider",
		ModelID:    "model",
		Generation: config.Generation{Thinking: "high"},
	})

	selection, err := model.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}

	data, err := json.Marshal(selection)
	if err != nil {
		t.Fatal(err)
	}

	if want := `{"provider_id":"provider","model_id":"model","thinking":"high"}`; string(data) != want {
		t.Fatalf("model response = %s, want %s", data, want)
	}
}
