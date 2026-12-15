package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func slowHub(t *testing.T) string {
	t.Helper()
	limit := textsTimeout
	textsTimeout = 20 * time.Millisecond
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
			w.Write([]byte("too late"))
		}
	}))
	t.Cleanup(func() {
		textsTimeout = limit
		hub.Close()
	})
	return hub.URL
}

func TestInfoPrintsTheLiveText(t *testing.T) {
	api := newFakeAPI(t)
	api.texts = "# Build your app on Launchd\n"
	out := &bytes.Buffer{}

	if err := execute(&CLI{Public: api.srv.URL, Out: out}, []string{"info"}); err != nil {
		t.Fatal(err)
	}

	if out.String() != api.texts {
		t.Errorf("output: %q", out)
	}
}

func TestInfoPrintsTheLinkWhenTheHubDoesNotAnswer(t *testing.T) {
	api := newFakeAPI(t)
	out := &bytes.Buffer{}

	if err := execute(&CLI{Public: api.srv.URL, Out: out}, []string{"info"}); err != nil {
		t.Fatal(err)
	}

	if out.String() != textsFallback(api.srv.URL) {
		t.Errorf("output: %q", out)
	}
}

func TestInfoLoadsTheHosts(t *testing.T) {
	limit := textsTimeout
	textsTimeout = time.Nanosecond
	defer func() { textsTimeout = limit }()
	site, _ := newFakeSite(t, http.StatusOK)
	cli := &CLI{Site: site.URL, ConfigDir: t.TempDir(), Out: &bytes.Buffer{}}

	execute(cli, []string{"info"})

	assertHosts(t, cli, "example.com")
}

func TestHelpPrintsTheUsageWithNoError(t *testing.T) {
	out := &bytes.Buffer{}

	if err := execute(&CLI{Out: out}, []string{"help"}); err != nil {
		t.Fatal(err)
	}

	if out.String() != usage {
		t.Errorf("output: %q", out)
	}
}

func TestLoginWritesASkillThatRunsInfo(t *testing.T) {
	isolateGit(t)
	api := newFakeAPI(t)
	api.texts = "# Build your app on Launchd\n"
	cli, claudeDir := newLoginCLI(t, api)
	cli.Public = api.srv.URL
	writeFiles(t, claudeDir, map[string]string{"skills/launchd/SKILL.md": "old"})

	if err := cli.Login(); err != nil {
		t.Fatal(err)
	}

	skill, err := os.ReadFile(filepath.Join(claudeDir, "skills", "launchd", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(skill), "---\nname: launchd\n") || !strings.Contains(string(skill), "golaunchd info") {
		t.Errorf("skill file holds %q", skill)
	}
	if strings.Contains(string(skill), api.texts) {
		t.Errorf("skill file holds a copy of the text: %q", skill)
	}
}

func TestLoginWritesNoInstructionsFile(t *testing.T) {
	isolateGit(t)
	api := newFakeAPI(t)
	cli, _ := newLoginCLI(t, api)

	if err := cli.Login(); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(cli.ConfigDir, "ai-instructions.md")); !os.IsNotExist(err) {
		t.Errorf("instructions file exists: %v", err)
	}
}

func TestMCPSendsTheLiveTextAsInstructions(t *testing.T) {
	env := newDeployEnv(t)
	env.api.texts = "# Build your app on Launchd\n"
	sess, cleanup := newMCPEnv(t, env.cli)
	defer cleanup()

	if instructions := sess.InitializeResult().Instructions; instructions != env.api.texts {
		t.Errorf("instructions: %q", instructions)
	}
}

func TestMCPSendsTheLinkWhenTheHubIsSlow(t *testing.T) {
	env := newDeployEnv(t)
	env.cli.Public = slowHub(t)
	sess, cleanup := newMCPEnv(t, env.cli)
	defer cleanup()

	if instructions := sess.InitializeResult().Instructions; instructions != textsFallback(env.cli.Public) {
		t.Errorf("instructions: %q", instructions)
	}
}
