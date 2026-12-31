package input

import (
	"github.com/vitaliiPsl/crappy-adk/kit"

	"github.com/vitaliipsl/crappy/harness/agent"
	"github.com/vitaliipsl/crappy/harness/execution"
)

func User(content ...kit.Content) execution.Request {
	message := kit.NewUserMessage(content...)
	message.Metadata = map[string]string{"origin": "user"}

	return execution.NewRequest(agent.ExecutorName, message)
}

func Scheduled(scheduleID, text string) execution.Request {
	message := kit.NewUserMessage(kit.NewTextContent(text))
	message.Metadata = map[string]string{"origin": "schedule", "schedule_id": scheduleID}

	return execution.NewRequest(agent.ExecutorName, message)
}

func JobCompletion(jobID, text string) execution.Request {
	message := kit.NewUserMessage(kit.NewTextContent(text))
	message.Metadata = map[string]string{"origin": "background", "job_id": jobID}

	return execution.NewRequest(agent.ExecutorName, message)
}
