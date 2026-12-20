package service

type Services struct {
	Sessions     *Sessions
	Executions   *Executions
	Interactions *Interactions
	Schedules    *Schedules
	Context      *ContextInspector
	Usage        *Usage
	Model        *Model
	MCP          *MCP
}
