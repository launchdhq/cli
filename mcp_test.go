package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func newMCPEnv(t *testing.T, cli *CLI) (*mcp.ClientSession, func()) {
	t.Helper()
	server := newMCPServer(cli)

	st, ct := mcp.NewInMemoryTransports()
	serverDone := make(chan error, 1)
	go func() { serverDone <- server.Run(context.Background(), st) }()

	client := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil)
	sess, err := client.Connect(context.Background(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	cleanup := func() {
		sess.Close()
		<-serverDone
	}
	return sess, cleanup
}

func TestMCPSendsTheTextAsInstructions(t *testing.T) {
	env := newDeployEnv(t)
	body := "# Launchd\n\n# Start a new app\n"
	writeFiles(t, env.cli.ConfigDir, map[string]string{"ai-instructions.md": body})
	sess, cleanup := newMCPEnv(t, env.cli)
	defer cleanup()

	if instructions := sess.InitializeResult().Instructions; instructions != body {
		t.Errorf("instructions: %q", instructions)
	}
}

func TestMCPSendsTheLlmsLineWithoutAnInstructionsFile(t *testing.T) {
	env := newDeployEnv(t)
	sess, cleanup := newMCPEnv(t, env.cli)
	defer cleanup()

	if instructions := sess.InitializeResult().Instructions; instructions != "Before you plan or change an app, read https://hub.launchd.eu/llms.txt.\n" {
		t.Errorf("instructions: %q", instructions)
	}
}

func TestMCPListsDeployAndStatus(t *testing.T) {
	env := newDeployEnv(t, "my-app")
	sess, cleanup := newMCPEnv(t, env.cli)
	defer cleanup()

	tools, err := sess.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}

	byName := map[string]string{}
	for _, tool := range tools.Tools {
		byName[tool.Name] = tool.Description
	}

	wantDeploy := "Use when the user wants to put an app live on Launchd. Launchd builds the app on its servers. Do not build or run the app on this computer."
	if byName["deploy"] != wantDeploy {
		t.Errorf("deploy description: %q", byName["deploy"])
	}
	wantStatus := "Shows the deployment status of a Launchd app: building, deployed or deployment failed. When the deployment failed, it shows the reason: the last lines of the build log, or why the app does not start. After the first health check, it also shows if the app answers now, and the reason when the app does not answer."
	if byName["status"] != wantStatus {
		t.Errorf("status description: %q", byName["status"])
	}
}

func TestMCPToolArgumentsTellTheAIWhatToPass(t *testing.T) {
	env := newDeployEnv(t)
	sess, cleanup := newMCPEnv(t, env.cli)
	defer cleanup()

	tools, err := sess.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}

	type schema struct {
		Properties map[string]struct {
			Description string `json:"description"`
		} `json:"properties"`
		Required []string `json:"required"`
	}
	schemas := map[string]schema{}
	for _, tool := range tools.Tools {
		raw, _ := json.Marshal(tool.InputSchema)
		var s schema
		if err := json.Unmarshal(raw, &s); err != nil {
			t.Fatal(err)
		}
		schemas[tool.Name] = s
	}

	want := []struct{ tool, arg, description string }{
		{"deploy", "zip_name", "The file name of the zip in Downloads, or the full path of the zip."},
		{"deploy", "replace", "Set to true only after the user says yes to replace the live app."},
		{"deploy", "database", "Set only after the user picks a database: sqlite, postgresql, json or none."},
		{"status", "name", "The app name that deploy gave."},
	}
	for _, w := range want {
		if got := schemas[w.tool].Properties[w.arg].Description; got != w.description {
			t.Errorf("%s %s description: %q", w.tool, w.arg, got)
		}
	}
	if !slices.Equal(schemas["deploy"].Required, []string{"zip_name"}) || !slices.Equal(schemas["status"].Required, []string{"name"}) {
		t.Errorf("required: deploy %v, status %v", schemas["deploy"].Required, schemas["status"].Required)
	}
}

func TestMCPDeployReturnsTheOutputAndWritesNothingToStdout(t *testing.T) {
	env := newDeployEnv(t, "my-app")
	env.cli.Downloads = t.TempDir()
	writeZip(t, filepath.Join(env.cli.Downloads, "my-app.zip"), map[string]string{"app.rb": "puts 1\n"})

	sess, cleanup := newMCPEnv(t, env.cli)
	defer cleanup()

	r, w, _ := os.Pipe()
	old := os.Stdout
	os.Stdout = w

	result, err := sess.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "deploy",
		Arguments: map[string]any{"zip_name": "my-app.zip"},
	})

	w.Close()
	os.Stdout = old
	var stdoutBuf bytes.Buffer
	io.Copy(&stdoutBuf, r)

	if err != nil {
		t.Fatal(err)
	}
	if stdoutBuf.Len() > 0 {
		t.Errorf("os.Stdout has %q", stdoutBuf.String())
	}
	var text strings.Builder
	for _, c := range result.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			text.WriteString(tc.Text)
		}
	}
	if !strings.Contains(text.String(), "The build started. Call status with the app name my-app") {
		t.Errorf("result does not say the build started: %q", text.String())
	}
}

func TestMCPDeployAsksBeforeReplacing(t *testing.T) {
	env := newDeployEnv(t, "my-app")
	env.api.taken["my-app"] = true
	env.cli.Downloads = t.TempDir()
	writeZip(t, filepath.Join(env.cli.Downloads, "my-app.zip"), map[string]string{"app.rb": "puts 1\n"})

	sess, cleanup := newMCPEnv(t, env.cli)
	defer cleanup()

	result, err := sess.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "deploy",
		Arguments: map[string]any{"zip_name": "my-app.zip"},
	})
	if err != nil {
		t.Fatal(err)
	}

	if result.IsError {
		t.Error("the replace question shows as an error")
	}
	var text strings.Builder
	for _, c := range result.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			text.WriteString(tc.Text)
		}
	}
	if !strings.Contains(text.String(), "Replace the live app my-app?") {
		t.Errorf("result does not ask about replace: %q", text.String())
	}
}

func TestMCPDeployGivesTheAppAddress(t *testing.T) {
	env := newDeployEnv(t, "my-app")
	env.cli.Downloads = t.TempDir()
	writeZip(t, filepath.Join(env.cli.Downloads, "my-app.zip"), map[string]string{"app.rb": "puts 1\n"})

	sess, cleanup := newMCPEnv(t, env.cli)
	defer cleanup()

	result, err := sess.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "deploy",
		Arguments: map[string]any{"zip_name": "my-app.zip"},
	})
	if err != nil {
		t.Fatal(err)
	}

	if text := mcpText(result); !strings.Contains(text, "The app address is https://my-app-tally.apps.golaunchd.eu.") {
		t.Errorf("result has no address: %q", text)
	}
}

func TestMCPStatusGivesTheDeploymentStatus(t *testing.T) {
	for _, test := range []struct{ status, want string }{
		{"building", "App my-app: building."},
		{"succeeded", "App my-app: deployed at https://my-app-tally.apps.golaunchd.eu."},
		{"failed", "App my-app: deployment failed.\nGem::MissingSpecError: rails"},
		{"no deployment", "App my-app: Launchd has no deployment of this app."},
	} {
		t.Run(test.status, func(t *testing.T) {
			env := newDeployEnv(t)
			env.api.statuses = []string{test.status}
			env.api.logTail = "Gem::MissingSpecError: rails"
			sess, cleanup := newMCPEnv(t, env.cli)
			defer cleanup()

			result, err := sess.CallTool(context.Background(), &mcp.CallToolParams{
				Name:      "status",
				Arguments: map[string]any{"name": "my-app"},
			})
			if err != nil {
				t.Fatal(err)
			}

			if text := mcpText(result); text != test.want {
				t.Errorf("got %q", text)
			}
		})
	}
}

func TestMCPStatusGivesTheHealthStatus(t *testing.T) {
	for _, test := range []struct {
		name   string
		health map[string]any
		want   string
	}{
		{"up", map[string]any{"status": "up", "reason": nil}, "App my-app: deployed at https://my-app-tally.apps.golaunchd.eu.\nThe app answers now."},
		{"down", map[string]any{"status": "down", "reason": "The address https://my-app-tally.apps.golaunchd.eu/ gave 503."},
			"App my-app: deployed at https://my-app-tally.apps.golaunchd.eu.\nThe app does not answer now. The reason:\nThe address https://my-app-tally.apps.golaunchd.eu/ gave 503."},
		{"not checked", nil, "App my-app: deployed at https://my-app-tally.apps.golaunchd.eu."},
	} {
		t.Run(test.name, func(t *testing.T) {
			env := newDeployEnv(t)
			env.api.statuses = []string{"succeeded"}
			env.api.health = test.health
			sess, cleanup := newMCPEnv(t, env.cli)
			defer cleanup()

			result, err := sess.CallTool(context.Background(), &mcp.CallToolParams{
				Name:      "status",
				Arguments: map[string]any{"name": "my-app"},
			})
			if err != nil {
				t.Fatal(err)
			}

			if text := mcpText(result); text != test.want {
				t.Errorf("got %q", text)
			}
		})
	}
}

func mcpText(result *mcp.CallToolResult) string {
	var text strings.Builder
	for _, c := range result.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			text.WriteString(tc.Text)
		}
	}
	return text.String()
}

func TestMCPLogsInOnceWhenLoggedOut(t *testing.T) {
	env := newDeployEnv(t, "my-app")
	os.Remove(env.cli.configPath())
	env.cli.OpenBrowser = env.api.openLogin
	env.cli.Downloads = t.TempDir()
	writeZip(t, filepath.Join(env.cli.Downloads, "my-app.zip"), map[string]string{"app.rb": "puts 1\n"})

	sess, cleanup := newMCPEnv(t, env.cli)
	defer cleanup()

	result, err := sess.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "deploy",
		Arguments: map[string]any{"zip_name": "my-app.zip"},
	})
	if err != nil {
		t.Fatal(err)
	}

	var text strings.Builder
	for _, c := range result.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			text.WriteString(tc.Text)
		}
	}
	if !strings.Contains(text.String(), "The build started. Call status with the app name my-app") {
		t.Errorf("result after auto-login: %q", text.String())
	}
}
