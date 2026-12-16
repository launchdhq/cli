package main

import (
	"slices"
	"strings"
	"testing"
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

func TestLogsAsksForTheOrganizationOfTheLogin(t *testing.T) {
	env := newDeployEnv(t)

	if err := execute(env.cli, []string{"logs", "crm"}); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(env.api.logsOrgs, []string{"tally"}) {
		t.Errorf("orgs %v", env.api.logsOrgs)
	}
}

func TestLogsWithOrgAsksForThatOrganization(t *testing.T) {
	env := newDeployEnv(t)

	if err := execute(env.cli, []string{"logs", "--org", "acme", "crm"}); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(env.api.logsOrgs, []string{"acme"}) {
		t.Errorf("orgs %v", env.api.logsOrgs)
	}
}

func TestDeployWithOrgFlagDeploysIntoThatOrganization(t *testing.T) {
	env := newDeployEnv(t)
	run(t, env.gitRoot, "init", "-q", "--bare", "acme/crm.git")
	writeFiles(t, env.appDir, map[string]string{"app.rb": "puts 1"})

	if err := execute(env.cli, []string{"deploy", "--org", "acme", "--no-browser"}); err != nil {
		t.Fatalf("%v\n%s", err, env.out)
	}

	if remote := run(t, env.appDir, "remote", "get-url", "launchd"); remote != env.cli.Git+"/acme/crm.git" {
		t.Errorf("remote %q", remote)
	}
}

func TestLogsOfAnUnknownAppSaysSo(t *testing.T) {
	env := newDeployEnv(t)

	err := execute(env.cli, []string{"logs", "shop"})

	if err == nil || !strings.Contains(err.Error(), "You have no app with the name shop.") {
		t.Errorf("error: %v", err)
	}
}
