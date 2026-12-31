package authorization

import "cmp"

type Decision string

const (
	Allow  Decision = "allow"
	Deny   Decision = "deny"
	Ask    Decision = "ask"
	Review Decision = "review"
)

type Policy struct {
	Default Decision            `yaml:"default" validate:"oneof=review ask deny"`
	Tools   map[string]Decision `yaml:"tools,omitempty" validate:"dive,keys,toolname,endkeys,oneof=allow deny ask review"`
}

func DefaultPolicy() Policy {
	return Policy{Default: Review}
}

func (p Policy) Decide(tool string) Decision {
	return cmp.Or(p.Tools[tool], p.Default, Review)
}
