package authorization

type Config struct {
	Policy   `yaml:",inline"`
	Reviewer *ReviewerConfig `yaml:"reviewer,omitempty"`
}

type ReviewerConfig struct {
	ProviderID string `yaml:"provider_id" validate:"required"`
	ModelID    string `yaml:"model_id" validate:"required"`
}

func DefaultConfig() Config {
	return Config{Policy: DefaultPolicy()}
}
