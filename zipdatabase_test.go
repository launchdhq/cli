package main

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func newZipEnv(t *testing.T, entries map[string]string) *deployEnv {
	env := newDeployEnv(t, "my-app")
	env.cli.Downloads = t.TempDir()
	writeZip(t, filepath.Join(env.cli.Downloads, "my-app.zip"), entries)
	return env
}

func mcpDeployText(t *testing.T, env *deployEnv, arguments map[string]any) (string, bool) {
	t.Helper()
	sess, cleanup := newMCPEnv(t, env.cli)
	defer cleanup()
	result, err := sess.CallTool(context.Background(), &mcp.CallToolParams{Name: "deploy", Arguments: arguments})
	if err != nil {
		t.Fatal(err)
	}
	var text strings.Builder
	for _, c := range result.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			text.WriteString(tc.Text)
		}
	}
	return text.String(), result.IsError
}

func TestDeployZipStopsWhenTheDatabaseIsNotClear(t *testing.T) {
	env := newZipEnv(t, map[string]string{"package.json": `{"dependencies":{"express":"4"}}`})

	_, err := env.cli.DeployZip("my-app.zip", false)

	if !errors.Is(err, errDatabaseNeeded) {
		t.Fatalf("got %v", err)
	}
	for _, want := range []string{"A data file (SQLite)", "A database server (PostgreSQL)", "A notes file (JSON)", "No saved data", "sqlite", "postgresql", "json", "none", "database"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error lacks %q:\n%v", want, err)
		}
	}
	if files := env.pushedFiles(t, "my-app"); len(files) != 0 {
		t.Errorf("pushed %v", files)
	}
}

func TestDeployZipAsksNothingWhenLaunchdTomlHasAValue(t *testing.T) {
	env := newZipEnv(t, map[string]string{"package.json": "{}", "launchd.toml": "database = \"none\"\n"})

	if _, err := env.cli.DeployZip("my-app.zip", false); err != nil {
		t.Fatalf("%v\n%s", err, env.out)
	}
}

func TestDeployZipWritesLaunchdTomlFromTheDatabaseValue(t *testing.T) {
	env := newZipEnv(t, map[string]string{"package.json": `{"dependencies":{"express":"4"}}`})
	env.cli.Database = "sqlite"

	if _, err := env.cli.DeployZip("my-app.zip", false); err != nil {
		t.Fatalf("%v\n%s", err, env.out)
	}

	if files := env.pushedFiles(t, "my-app"); !slices.Equal(files, []string{"launchd.toml", "package.json"}) {
		t.Errorf("pushed %v", files)
	}
}

func TestDeployZipRefusesAnUnknownDatabaseValue(t *testing.T) {
	env := newZipEnv(t, map[string]string{"app.rb": "puts 1"})
	env.cli.Database = "mysql"

	_, err := env.cli.DeployZip("my-app.zip", false)

	if err == nil || errors.Is(err, errDatabaseNeeded) || !strings.Contains(err.Error(), "mysql") {
		t.Fatalf("got %v", err)
	}
	if files := env.pushedFiles(t, "my-app"); len(files) != 0 {
		t.Errorf("pushed %v", files)
	}
}

func TestMCPDeployAsksWhichDatabaseWithoutAnError(t *testing.T) {
	env := newZipEnv(t, map[string]string{"package.json": `{"dependencies":{"express":"4"}}`})

	text, isError := mcpDeployText(t, env, map[string]any{"zip_name": "my-app.zip"})

	if isError {
		t.Error("the database question shows as an error")
	}
	if !strings.Contains(text, "A database server (PostgreSQL)") {
		t.Errorf("result does not ask about the database: %q", text)
	}
}

func TestMCPDeployPassesTheDatabaseValue(t *testing.T) {
	env := newZipEnv(t, map[string]string{"package.json": `{"dependencies":{"express":"4"}}`})

	text, isError := mcpDeployText(t, env, map[string]any{"zip_name": "my-app.zip", "database": "postgresql"})

	if isError || !strings.Contains(text, "The build started") {
		t.Errorf("result: %q (error %v)", text, isError)
	}
	if files := env.pushedFiles(t, "my-app"); !slices.Contains(files, "launchd.toml") {
		t.Errorf("pushed %v", files)
	}
}

func TestMCPDeployRefusesAnUnknownDatabaseValueAsAnError(t *testing.T) {
	env := newZipEnv(t, map[string]string{"app.rb": "puts 1"})

	text, isError := mcpDeployText(t, env, map[string]any{"zip_name": "my-app.zip", "database": "mysql"})

	if !isError || !strings.Contains(text, "mysql") {
		t.Errorf("result: %q (error %v)", text, isError)
	}
}
