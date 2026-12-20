package service

import (
	"context"

	"github.com/vitaliipsl/crappy/internal/config"
)

type ModelSelection struct {
	ProviderID string `json:"provider_id"`
	ModelID    string `json:"model_id"`
	Thinking   string `json:"thinking,omitempty"`
}

type Model struct {
	selection ModelSelection
}

func NewModel(cfg config.Config) *Model {
	return &Model{selection: ModelSelection{
		ProviderID: cfg.ProviderID,
		ModelID:    cfg.ModelID,
		Thinking:   cfg.Generation.Thinking,
	}}
}

func (s *Model) Get(context.Context) (ModelSelection, error) {
	return s.selection, nil
}
