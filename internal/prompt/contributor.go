package prompt

import (
	"context"

	"github.com/vitaliipsl/crappy/harness/agent"

	"github.com/vitaliiPsl/crappy-adk/kit"
)

const instructions = `Use ask_user when you need an answer to proceed. Explain the decision briefly and offer a few useful choices when appropriate. The user can also answer in their own words.
ask_user waits for the user's answer. Continue the work using that answer. Cancellation supplies no answer.
Use notify_user for important updates the user should see before you finish when work can continue without an answer. Skip routine progress and avoid repeating your final reply.`

type Contributor struct{}

func NewContributor() *Contributor {
	return &Contributor{}
}

func (*Contributor) Contribute(_ context.Context, build agent.BuildContext) (agent.Contribution, error) {
	return agent.Contribution{
		Source:       "User interaction",
		Instructions: []string{instructions},
		Tools: []kit.Tool{
			NewAskTool(build.Interactions, build.ExecutionID),
			NewNotifyTool(build.Interactions, build.ExecutionID),
		},
	}, nil
}
