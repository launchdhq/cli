package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestMain(m *testing.M) {
	keyring.MockInit()
	os.Exit(m.Run())
}

func loggedInCLI(t *testing.T) *CLI {
	isolateGit(t)
	api := newFakeAPI(t)
	cli := &CLI{API: api.srv.URL, Git: "https://git.launchd.eu", ConfigDir: t.TempDir(), Out: &bytes.Buffer{}, OpenBrowser: api.openLogin}
	if err := cli.Login(); err != nil {
		t.Fatal(err)
	}
	return cli
}

func TestLoginKeepsTheLaunchdTokenInTheKeychain(t *testing.T) {
	keyring.MockInit()

	cli := loggedInCLI(t)

	if token, err := keyring.Get(keychainService, "tally"); err != nil || token != launchdToken {
		t.Errorf("keychain holds %q, %v", token, err)
	}
	if file, _ := os.ReadFile(cli.configPath()); strings.Contains(string(file), launchdToken) {
		t.Errorf("config file holds the token: %q", file)
	}
	if saved, err := cli.loadConfig(); err != nil || saved != (config{Username: "tally", Token: launchdToken}) {
		t.Errorf("loadConfig gives %+v, %v", saved, err)
	}
}

func TestLoginKeepsTheLaunchdTokenInTheConfigFileWithoutAKeychain(t *testing.T) {
	keyring.MockInitWithError(errors.New("no keychain"))
	t.Cleanup(keyring.MockInit)

	cli := loggedInCLI(t)

	info, err := os.Stat(filepath.Join(cli.ConfigDir, "config.json"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("config file: %v, mode %v", err, info.Mode().Perm())
	}
	if saved, err := cli.loadConfig(); err != nil || saved != (config{Username: "tally", Token: launchdToken}) {
		t.Errorf("loadConfig gives %+v, %v", saved, err)
	}
}

func TestLogoutDeletesTheKeychainToken(t *testing.T) {
	keyring.MockInit()
	cli := loggedInCLI(t)

	if err := cli.Logout(); err != nil {
		t.Fatal(err)
	}

	if _, err := keyring.Get(keychainService, "tally"); !errors.Is(err, keyring.ErrNotFound) {
		t.Errorf("keychain still holds the token: %v", err)
	}
}
