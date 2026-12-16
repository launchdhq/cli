package main

import (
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

func TestLogsOfAnUnknownAppSaysSo(t *testing.T) {
	env := newDeployEnv(t)

	err := execute(env.cli, []string{"logs", "shop"})

	if err == nil || !strings.Contains(err.Error(), "You have no app with the name shop.") {
		t.Errorf("error: %v", err)
	}
}
