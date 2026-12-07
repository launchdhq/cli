package main

import (
	"slices"
	"strings"
	"testing"
)

var noStartCommand = appProblem{
	Found: "Launchd found package.json with no start command.",
	Why:   "Launchd builds an app that has package.json as a Node app, and a Node app with no start command does not start.",
	Fix:   "For a static site, delete package.json. For a Node app, add a start script to package.json.",
}

func TestDeployStopsBeforeThePushWhenTheCheckFails(t *testing.T) {
	env := newDeployEnv(t, "crm")
	env.api.problems = []appProblem{noStartCommand}
	writeFiles(t, env.appDir, map[string]string{"index.html": "<html>", "package.json": `{"type":"module"}`, "launchd.toml": "database = \"none\"\n"})

	err := env.cli.Deploy("", true)

	if err == nil || err.Error() != noStartCommand.Found+" "+noStartCommand.Why+" "+noStartCommand.Fix {
		t.Fatalf("got %v", err)
	}
	if files := env.pushedFiles(t, "crm"); len(files) != 0 {
		t.Errorf("pushed %v", files)
	}
}

func TestDeploySendsTheTopFilesAndPackageJSONToTheCheck(t *testing.T) {
	env := newDeployEnv(t, "crm")
	writeFiles(t, env.appDir, map[string]string{
		"index.html": "<html>", "package.json": `{"main":"server.js"}`, "launchd.toml": "database = \"none\"\n",
		"public/logo.svg": "<svg>", "public/app.css": "", "src/server.js": "", ".gitignore": "node_modules\n", "node_modules/x/index.js": "",
	})

	if err := env.cli.Deploy("", true); err != nil {
		t.Fatalf("%v\n%s", err, env.out)
	}

	slices.Sort(env.api.checkedPaths)
	if want := []string{".gitignore", "index.html", "launchd.toml", "package.json", "public/app.css"}; !slices.Equal(env.api.checkedPaths, want) {
		t.Errorf("checked %v, want %v", env.api.checkedPaths, want)
	}
	if env.api.checkedFiles["package.json"] != `{"main":"server.js"}` || len(env.api.checkedFiles) != 1 {
		t.Errorf("checked files %v", env.api.checkedFiles)
	}
}

func TestDeployZipStopsBeforeThePushWhenTheCheckFails(t *testing.T) {
	env := newZipEnv(t, map[string]string{"index.html": "<html>", "package.json": `{"type":"module"}`, "launchd.toml": "database = \"none\"\n"})
	env.api.problems = []appProblem{noStartCommand}

	_, err := env.cli.DeployZip("my-app.zip", false)

	if err == nil || !strings.Contains(err.Error(), noStartCommand.Fix) {
		t.Fatalf("got %v", err)
	}
	if files := env.pushedFiles(t, "my-app"); len(files) != 0 {
		t.Errorf("pushed %v", files)
	}
}
