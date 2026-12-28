package prompt

import (
	"errors"
	"strings"

	"github.com/vitaliipsl/crappy/harness/interaction"

	"github.com/vitaliiPsl/crappy-adk/kit"
	"github.com/vitaliiPsl/crappy-adk/x/tool"
)

const (
	AskToolName    = "ask_user"
	NotifyToolName = "notify_user"
)

type askInput struct {
	Question string               `json:"question" jsonschema:"The question and the context needed to answer it"`
	Choices  []interaction.Choice `json:"choices,omitempty" jsonschema:"Optional choices with unique IDs, labels, and optional descriptions; free-text answers are also allowed"`
}

type notifyInput struct {
	Message string `json:"message" jsonschema:"A short update for the user"`
}

func NewAskTool(prompter interaction.Prompter, executionID string) kit.Tool {
	return tool.MustNew(AskToolName, "Ask the user for information or a decision that materially blocks the work, then wait for their answer.",
		func(run *kit.RunContext, input askInput) (interaction.Answer, error) {
			if strings.TrimSpace(input.Question) == "" {
				return interaction.Answer{}, errors.New("question must not be empty")
			}

			return prompter.Ask(run.Context, executionID, interaction.Question{Text: input.Question, Choices: input.Choices})
		})
}

func NewNotifyTool(prompter interaction.Prompter, executionID string) kit.Tool {
	return tool.MustNew(NotifyToolName, "Share an important update with the user while continuing work. Use ask_user for questions.",
		func(run *kit.RunContext, input notifyInput) (string, error) {
			message := strings.TrimSpace(input.Message)
			if message == "" {
				return "", errors.New("message must not be empty")
			}

			if err := prompter.Notify(run.Context, executionID, message); err != nil {
				return "", err
			}

			return "Update recorded", nil
		})
}
