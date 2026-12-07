package main

import (
	"context"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func askLaunchd(t *testing.T, env *deployEnv, question string) (string, bool) {
	t.Helper()
	sess, cleanup := newMCPEnv(t, env.cli)
	defer cleanup()
	result, err := sess.CallTool(context.Background(), &mcp.CallToolParams{Name: "ask_launchd", Arguments: map[string]any{"question": question}})
	if err != nil {
		t.Fatal(err)
	}
	return result.Content[0].(*mcp.TextContent).Text, result.IsError
}

func TestMCPAskLaunchdToolGivesTheAnswers(t *testing.T) {
	env := newDeployEnv(t)

	text, isError := askLaunchd(t, env, "Can the app send email & SMS?")

	if isError || text != "Can the app send email?\nYes, through an outside email service, such as Gmail." {
		t.Errorf("result: %v %q", isError, text)
	}
	if env.api.asked != "Can the app send email & SMS?" {
		t.Errorf("asked %q", env.api.asked)
	}
}

func TestMCPAskLaunchdToolSaysSoWhenTheQuestionIsTooLong(t *testing.T) {
	env := newDeployEnv(t)

	text, isError := askLaunchd(t, env, strings.Repeat("email ", 100))

	if !isError || text != "Launchd refused the question. Send one question of 1 to 500 characters." {
		t.Errorf("result: %v %q", isError, text)
	}
}

func TestMCPAskLaunchdToolSaysSoWhenTheQuestionIsEmpty(t *testing.T) {
	env := newDeployEnv(t)

	text, isError := askLaunchd(t, env, " ")

	if !isError || text != "Launchd refused the question. Send one question of 1 to 500 characters." {
		t.Errorf("result: %v %q", isError, text)
	}
}
