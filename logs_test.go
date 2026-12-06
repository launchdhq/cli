package main

import (
	"context"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestLogsPrintsTheDeployLogAndTheAppLog(t *testing.T) {
	env := newDeployEnv(t)

	if err := execute(env.cli, []string{"logs", "crm"}); err != nil {
		t.Fatal(err)
	}

	want := "Deploy log (failed):\nBuilding\nERROR: failed to build\n\nApp log:\nListening on 0.0.0.0:80\n"
	if env.out.String() != want {
		t.Errorf("output: %q", env.out.String())
	}
}

func TestLogsOfAnUnknownAppSaysSo(t *testing.T) {
	env := newDeployEnv(t)

	err := execute(env.cli, []string{"logs", "shop"})

	if err == nil || !strings.Contains(err.Error(), "You have no app with the name shop.") {
		t.Errorf("error: %v", err)
	}
}

func TestMCPLogsToolGivesBothLogs(t *testing.T) {
	env := newDeployEnv(t)
	sess, cleanup := newMCPEnv(t, env.cli)
	defer cleanup()

	result, err := sess.CallTool(context.Background(), &mcp.CallToolParams{Name: "logs", Arguments: map[string]any{"name": "crm"}})
	if err != nil {
		t.Fatal(err)
	}

	text := result.Content[0].(*mcp.TextContent).Text
	if result.IsError || !strings.Contains(text, "ERROR: failed to build") || !strings.Contains(text, "Listening on 0.0.0.0:80") {
		t.Errorf("result: %v %q", result.IsError, text)
	}
}
