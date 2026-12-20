package service

import "github.com/vitaliipsl/crappy/internal/clients"

type Services struct {
	Clients      *clients.Registry
	Sessions     *Sessions
	Executions   *Executions
	Interactions *Interactions
	Schedules    *Schedules
	Context      *ContextInspector
	Usage        *Usage
	Model        *Model
	MCP          *MCP
}
