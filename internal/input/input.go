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

func Automated(text string, metadata map[string]string) execution.Request {
	message := kit.NewUserMessage(kit.NewTextContent(text))
	message.Metadata = make(map[string]string, len(metadata))

	for key, value := range metadata {
		if value != "" {
			message.Metadata[key] = value
		}
	}

	return execution.NewRequest(agent.ExecutorName, message)
}
