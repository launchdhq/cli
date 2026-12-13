package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const siteConfig = `{"hub_url":"https://hub.example.com","auth_url":"https://auth.example.com","git_url":"https://git.example.com","contact":"info@example.com","git_email_domain":"users.noreply.example.com"}`

func newFakeSite(t *testing.T, status int) (*httptest.Server, *atomic.Int32) {
	requests := &atomic.Int32{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path != "/api/v1/cli/config" || status != http.StatusOK {
			http.Error(w, "no", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(siteConfig))
	}))
	t.Cleanup(srv.Close)
	return srv, requests
}

func writeHostsCache(t *testing.T, configDir string, fetchedAt time.Time) {
	data, _ := json.Marshal(hosts{HubURL: "https://hub.cached.com", AuthURL: "https://auth.cached.com", GitURL: "https://git.cached.com", GitEmailDomain: "users.noreply.cached.com", FetchedAt: fetchedAt})
	if err := os.WriteFile(filepath.Join(configDir, "hosts.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func assertHosts(t *testing.T, cli *CLI, domain string) {
	t.Helper()
	got := []string{cli.Public, cli.API, cli.Git, cli.GitEmailDomain}
	want := []string{"https://hub." + domain, "https://auth." + domain, "https://git." + domain, "users.noreply." + domain}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("hosts = %v, want %v", got, want)
	}
}

func TestHostsComeFromTheSiteAndAreCached(t *testing.T) {
	site, requests := newFakeSite(t, http.StatusOK)
	cli := &CLI{Site: site.URL, ConfigDir: t.TempDir()}
	if err := cli.loadHosts(); err != nil {
		t.Fatal(err)
	}
	assertHosts(t, cli, "example.com")

	again := &CLI{Site: site.URL, ConfigDir: cli.ConfigDir}
	if err := again.loadHosts(); err != nil {
		t.Fatal(err)
	}
	assertHosts(t, again, "example.com")
	if requests.Load() != 1 {
		t.Errorf("site requests = %d, want 1", requests.Load())
	}
}

func TestHostsFromTheSiteReplaceACacheOlderThanOneDay(t *testing.T) {
	site, _ := newFakeSite(t, http.StatusOK)
	cli := &CLI{Site: site.URL, ConfigDir: t.TempDir()}
	writeHostsCache(t, cli.ConfigDir, time.Now().Add(-25*time.Hour))
	if err := cli.loadHosts(); err != nil {
		t.Fatal(err)
	}
	assertHosts(t, cli, "example.com")
}

func TestHostsUseAnOldCacheWhenTheSiteFails(t *testing.T) {
	site, _ := newFakeSite(t, http.StatusInternalServerError)
	cli := &CLI{Site: site.URL, ConfigDir: t.TempDir()}
	writeHostsCache(t, cli.ConfigDir, time.Now().Add(-72*time.Hour))
	if err := cli.loadHosts(); err != nil {
		t.Fatal(err)
	}
	assertHosts(t, cli, "cached.com")
}

func TestHostsFailWhenTheSiteFailsAndNoCacheExists(t *testing.T) {
	site, _ := newFakeSite(t, http.StatusInternalServerError)
	cli := &CLI{Site: site.URL, ConfigDir: t.TempDir()}
	err := cli.loadHosts()
	if err == nil || !strings.Contains(err.Error(), "Cannot read the Launchd settings from "+site.URL) {
		t.Errorf("err = %v", err)
	}
}

func TestCommandsLoadTheHostsFirst(t *testing.T) {
	site, _ := newFakeSite(t, http.StatusOK)
	for _, args := range [][]string{{"logs", "crm"}, {"check"}} {
		cli := &CLI{Site: site.URL, ConfigDir: t.TempDir(), Dir: t.TempDir(), Out: &bytes.Buffer{}}
		execute(cli, args)
		assertHosts(t, cli, "example.com")
	}
}

func TestUnknownCommandsDoNotLoadTheHosts(t *testing.T) {
	site, requests := newFakeSite(t, http.StatusOK)
	execute(&CLI{Site: site.URL, ConfigDir: t.TempDir()}, []string{"help"})
	if requests.Load() != 0 {
		t.Errorf("site requests = %d, want 0", requests.Load())
	}
}

func TestTheTextsLinkToTheHubFromTheSite(t *testing.T) {
	if !strings.Contains(aiInstructions("https://hub.example.com"), "Invites and secrets are on https://hub.example.com/apps.") {
		t.Errorf("aiInstructions does not link to the hub: %q", aiInstructions("https://hub.example.com"))
	}
	if textsFallback("https://hub.example.com") != "Before you plan or change an app, read https://hub.example.com/llms.txt.\n" {
		t.Errorf("textsFallback = %q", textsFallback("https://hub.example.com"))
	}
}
