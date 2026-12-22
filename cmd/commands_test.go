package main

import "testing"

func TestParseCommand(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		args    []string
		command string
		target  string
	}{
		{nil, "", ""},
		{[]string{"status"}, commandStatus, ""},
		{[]string{"stop"}, commandStop, ""},
		{[]string{"--serve"}, commandServe, ""},
		{[]string{"provider", "login", "chatgpt"}, commandProviderLogin, "chatgpt"},
		{[]string{"provider", "logout", "work"}, commandProviderLogout, "work"},
		{[]string{"mcp", "login", "github"}, commandMCPLogin, "github"},
	} {
		command, target, err := parseCommand(test.args)
		if err != nil || command != test.command || target != test.target {
			t.Errorf("parseCommand(%q) = %q, %q, %v", test.args, command, target, err)
		}
	}
}

func TestParseCommandRejectsInvalidArguments(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{
		{"login", "work"},
		{"logout", "work"},
		{"provider", "login"},
		{"provider", "logout"},
		{"mcp", "login"},
		{"mcp", "login", "work", "extra"},
		{"unknown", "login", "work"},
	} {
		if _, _, err := parseCommand(args); err == nil {
			t.Errorf("accepted %q", args)
		}
	}
}
