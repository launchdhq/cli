package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestCheckPrintsEachProblemWithItsFix(t *testing.T) {
	env := newDeployEnv(t)
	env.api.problems = []appProblem{noStartCommand}
	writeFiles(t, env.appDir, map[string]string{"index.html": "<html>", "package.json": `{"type":"module"}`, "public/logo.svg": "<svg>", "src/app.js": ""})

	err := execute(env.cli, []string{"check"})

	if err == nil || err.Error() != noStartCommand.Found+" "+noStartCommand.Why+" "+noStartCommand.Fix {
		t.Fatalf("got %v", err)
	}
	slices.Sort(env.api.checkedPaths)
	if want := []string{"index.html", "package.json", "public/logo.svg"}; !slices.Equal(env.api.checkedPaths, want) {
		t.Errorf("checked %v, want %v", env.api.checkedPaths, want)
	}
	if env.api.checkedFiles["package.json"] != `{"type":"module"}` {
		t.Errorf("checked files %v", env.api.checkedFiles)
	}
	if _, err := os.Stat(filepath.Join(env.appDir, ".git")); err == nil {
		t.Error("check made a Git repo")
	}
}

func TestCheckSaysSoWhenLaunchdFindsNoProblems(t *testing.T) {
	env := newDeployEnv(t)
	writeFiles(t, env.appDir, map[string]string{"index.html": "<html>"})

	if err := execute(env.cli, []string{"check"}); err != nil {
		t.Fatal(err)
	}

	if env.out.String() != "Launchd found no problems.\n" {
		t.Errorf("output: %q", env.out.String())
	}
}

func TestCheckOfAFolderWithNoFilesSaysSo(t *testing.T) {
	env := newDeployEnv(t)

	err := execute(env.cli, []string{"check"})

	if err == nil || err.Error() != "This folder has no files. Run golaunchd check in the folder of the app." {
		t.Fatalf("got %v", err)
	}
	if env.out.Len() != 0 {
		t.Errorf("output: %q", env.out.String())
	}
}

func TestCheckFollowsGitignoreInAGitRepo(t *testing.T) {
	env := newDeployEnv(t)
	writeFiles(t, env.appDir, map[string]string{"app.rb": "", ".gitignore": "index.html\n", "index.html": "<html>"})
	run(t, env.appDir, "init", "-q", "-b", "main")

	if err := execute(env.cli, []string{"check"}); err != nil {
		t.Fatal(err)
	}

	slices.Sort(env.api.checkedPaths)
	if want := []string{".gitignore", "app.rb"}; !slices.Equal(env.api.checkedPaths, want) {
		t.Errorf("checked %v, want %v", env.api.checkedPaths, want)
	}
}
