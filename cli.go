package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/zalando/go-keyring"
)

const (
	dotEnvFiles       = ":(glob)**/.env"
	deployTimeout     = 20 * time.Minute
	pushTokenVariable = "LAUNCHD_PUSH_TOKEN"
	keychainService   = "golaunchd"
)

// The empty helper first drops every configured helper, so that no store or keychain helper saves the push token.
var pushCredential = []string{"-c", "credential.helper=", "-c", "credential.helper=!f() { echo \"password=$" + pushTokenVariable + "\"; }; f"}

func aiInstructions(hubURL string) string {
	return `# Launchd

Launchd puts a web app live at its own address. Only the people that the builder invites can open it.
If you can run commands on the builder's computer, use these commands:

- ` + "`golaunchd deploy`" + `: run it in the app folder. It deploys the app and prints its address.
  - ` + "`--name <app name>`" + ` sets the app name. The default is the folder name. Use it when the name is taken.
  - ` + "`--database <sqlite, postgresql, json or none>`" + ` writes launchd.toml. Use it when Launchd cannot find which database the app needs.
  - ` + "`--no-browser`" + ` does not open the app page in the browser.
- ` + "`golaunchd check`" + `: run it in the app folder while you build the app, and before you deploy. It does not deploy the app. It prints each problem that Launchd found, with the cause and the fix. It reads only the file names and package.json, so it cannot find all problems. It needs no login.
- ` + "`golaunchd logs <app name>`" + `: prints the deploy log and the app log. The deploy log has all the lines of the last deploy. The app log has the last 100 lines that the app printed. Use the command when a deploy failed or the app does not work. The app log can show a value that the app prints, for example a secret. Do not write such a value in your reply.
- ` + "`golaunchd login`" + `: run it when a command says that the login ended.
- ` + "`golaunchd logout`" + `: logs this computer out.

` + "`golaunchd deploy`" + ` sends the values in ` + "`.env`" + ` as secrets, and never pushes the ` + "`.env`" + ` file.
When the deployment fails, it prints "Deployment failed" and the reason: the last lines of the build log, or why the app does not start.
Invites and secrets are on ` + hubURL + `/apps.
Keep SQLite files and uploaded files in the folder in ` + "`$DATA_DIR`" + `. Files in other folders are lost on each deploy.
If the Dockerfile sets a non-root USER, the Dockerfile must create /data and give it to that user.
`
}

const skillFrontMatter = `---
name: launchd
description: Use when the user wants to build, plan, change or install a web app, or put it on Launchd.
---

`

func textsFallback(hubURL string) string {
	return "Before you plan or change an app, read " + hubURL + "/llms.txt.\n"
}

var (
	errLoggedOut   = errors.New("You are not logged in, or your login ended. Run golaunchd login.")
	errBuildFailed = errors.New("The deploy failed.")
	errNotFound    = errors.New("not found")
	notAppNameChar = regexp.MustCompile(`[^a-z0-9]+`)
	httpClient     = &http.Client{Timeout: 30 * time.Second}
)

type CLI struct {
	Site, API, Git, Public, GitEmailDomain         string
	ConfigDir, ClaudeDir, Dir, Downloads, Database string
	In                                             io.Reader
	Out                                            io.Writer
	Interactive                                    bool
	OpenBrowser                                    func(string) error
	PollInterval, DeployWait                       time.Duration
}

type loginAnswer struct {
	Code, Skill string
}

type config struct {
	Username string `json:"username"`
	Token    string `json:"token,omitempty"`
}

type appStatus struct {
	Deployment struct {
		Status  string `json:"status"`
		LogTail string `json:"log_tail"`
	} `json:"deployment"`
	Health struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	} `json:"health"`
	Host string `json:"-"`
}

func (c *CLI) Login() error {
	verifier, state := randomString(), randomString()
	challenge := sha256.Sum256([]byte(verifier))
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	codes := make(chan loginAnswer, 1)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/callback" || r.URL.Query().Get("state") != state {
			http.Error(w, "This login link is not valid. Run golaunchd login again.", http.StatusBadRequest)
			return
		}
		http.Redirect(w, r, c.API+"/cli/logged-in", http.StatusFound)
		select {
		case codes <- loginAnswer{Code: r.URL.Query().Get("code"), Skill: r.URL.Query().Get("skill")}:
		default:
		}
	})}
	go server.Serve(listener)
	defer server.Shutdown(context.Background())

	skill := "missing"
	if _, err := os.Stat(filepath.Join(c.ClaudeDir, "skills", "launchd", "SKILL.md")); err == nil {
		skill = "present"
	}
	address := c.API + "/cli/authorize?" + url.Values{
		"redirect_uri":   {"http://" + listener.Addr().String() + "/callback"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"state":          {state},
		"skill":          {skill},
	}.Encode()
	fmt.Fprintf(c.Out, "Log in to Launchd in your browser. If the browser does not open, open this address:\n%s\n", address)
	c.OpenBrowser(address)

	var answer loginAnswer
	select {
	case answer = <-codes:
	case <-time.After(10 * time.Minute):
		return errors.New("The login did not finish in 10 minutes. Run golaunchd login again.")
	}
	var tokens struct {
		LaunchdToken string `json:"launchd_token"`
		Username     string `json:"username"`
		Email        string `json:"email"`
	}
	if _, err := c.request(http.MethodPost, "/api/v1/cli/token", "", map[string]string{"code": answer.Code, "code_verifier": verifier}, &tokens); err != nil {
		return err
	}
	if err := c.forgetGitToken(tokens.Username); err != nil {
		return err
	}
	if err := c.saveConfig(config{Username: tokens.Username, Token: tokens.LaunchdToken}); err != nil {
		return err
	}
	body := aiInstructions(c.Public) + "\n" + c.downloadTexts()
	instructions := filepath.Join(c.ConfigDir, "ai-instructions.md")
	if err := os.WriteFile(instructions, []byte(body), 0o644); err != nil {
		return err
	}
	if answer.Skill == "yes" || skill == "present" {
		if err := c.writeSkill(body); err != nil {
			return err
		}
	}
	who := tokens.Username
	if tokens.Email != "" {
		who = fmt.Sprintf("%s (username: %s)", tokens.Email, tokens.Username)
	}
	fmt.Fprintf(c.Out, "You are logged in as %s.\nTo let an AI tool run golaunchd, give it this file: %s\n", who, instructions)
	return nil
}

func (c *CLI) downloadTexts() string {
	response, err := httpClient.Get(c.Public + "/ai/build-your-app.txt")
	if err != nil {
		return textsFallback(c.Public)
	}
	defer response.Body.Close()
	texts, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode != http.StatusOK {
		return textsFallback(c.Public)
	}
	return string(texts)
}

func (c *CLI) writeSkill(body string) error {
	dir := filepath.Join(c.ClaudeDir, "skills", "launchd")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(skillFrontMatter+body), 0o644)
}

func (c *CLI) Logout() error {
	cfg, err := c.loadConfig()
	if err != nil {
		fmt.Fprintln(c.Out, "You are not logged in.")
		return nil
	}
	if _, err := c.request(http.MethodDelete, "/api/v1/cli/token", cfg.Token, nil, nil); err != nil && !errors.Is(err, errLoggedOut) && !errors.Is(err, errNotFound) {
		return err
	}
	if err := c.forgetGitToken(cfg.Username); err != nil {
		return err
	}
	keyring.Delete(keychainService, cfg.Username)
	if err := os.Remove(c.configPath()); err != nil {
		return err
	}
	fmt.Fprintln(c.Out, "You are logged out.")
	return nil
}

func (c *CLI) Deploy(name string, noBrowser bool) error {
	cfg, err := c.loadConfig()
	if err != nil {
		return errLoggedOut
	}
	if _, err := os.Stat(filepath.Join(c.Dir, ".git")); err != nil {
		if _, err := c.git("init", "-q", "-b", "main"); err != nil {
			return err
		}
	}
	if err := c.checkApp(); err != nil {
		return err
	}
	if err := c.checkDatabase(); err != nil {
		return err
	}

	var host string
	remote, err := c.git("remote", "get-url", "launchd")
	firstDeploy := err != nil
	if firstDeploy {
		if name == "" {
			name = filepath.Base(c.Dir)
		}
		if name, host, err = c.pickName(cfg.Token, name); err != nil {
			return err
		}
	} else {
		remoteName := strings.TrimSuffix(path.Base(remote), ".git")
		if name != "" && appName(name) != remoteName {
			fmt.Fprintf(c.Out, "This folder deploys as %s, the name in its launchd remote.\n", remoteName)
		}
		name = remoteName
		if host, _, err = c.checkName(cfg.Token, name); err != nil {
			return err
		}
	}

	var rules map[string][]string
	if _, err := c.request(http.MethodGet, "/api/v1/env-rules", cfg.Token, nil, &rules); err != nil {
		return err
	}
	secrets, err := c.readSecrets(rules)
	if err != nil {
		return err
	}
	// deployer creates the app record only after the first push, so the first deploy sends the secrets at the end.
	// A first push that failed after the remote was added also leaves no app record.
	secretsAfterBuild := firstDeploy
	if !firstDeploy {
		err := c.sendSecrets(cfg.Token, name, secrets)
		secretsAfterBuild = errors.Is(err, errNotFound)
		if err != nil && !secretsAfterBuild {
			return err
		}
	}

	if err := c.commitAndPush(cfg, name, firstDeploy); err != nil {
		return err
	}

	fmt.Fprintln(c.Out, "Building. This can take some minutes.")
	status, err := c.waitForDeploy(cfg.Token, name)
	if err != nil {
		return err
	}
	if secretsAfterBuild && len(secrets) > 0 {
		if err := c.sendSecrets(cfg.Token, name, secrets); err != nil {
			return err
		}
		fmt.Fprintln(c.Out, "The first build started before Launchd had the secrets. Run golaunchd deploy again to use them.")
	}
	if status.Deployment.Status == "failed" {
		fmt.Fprintf(c.Out, "Deployment failed. The reason:\n%s\n", status.Deployment.LogTail)
		return errBuildFailed
	}

	fmt.Fprintf(c.Out, "Your app is deployed at https://%s\n", host)
	if !noBrowser {
		fmt.Fprintf(c.Out, "Invite people on the app page: %s/apps/%s\n", c.Public, url.PathEscape(name))
		c.OpenBrowser("https://" + host)
	}
	return nil
}

func (c *CLI) pickName(token, name string) (string, string, error) {
	answers := bufio.NewReader(c.In)
	for {
		name = appName(name)
		problem := "The app name must have a letter or a digit."
		if name != "" {
			host, available, err := c.checkName(token, name)
			if err != nil || available {
				return name, host, err
			}
			problem = fmt.Sprintf("The app name %s is taken.", name)
		}
		if !c.Interactive {
			return "", "", fmt.Errorf("%s Run golaunchd deploy --name <another name>.", problem)
		}
		fmt.Fprintf(c.Out, "%s Type another app name: ", problem)
		answer, err := answers.ReadString('\n')
		if err != nil && answer == "" {
			return "", "", fmt.Errorf("%s Run golaunchd deploy --name <another name>.", problem)
		}
		name = answer
	}
}

func (c *CLI) checkName(token, name string) (string, bool, error) {
	var answer struct {
		Host      string `json:"host"`
		Available bool   `json:"available"`
	}
	_, err := c.request(http.MethodGet, "/api/v1/apps/available?name="+url.QueryEscape(name), token, nil, &answer)
	return answer.Host, answer.Available, err
}

// appName gives the name that Forgejo and the app host both accept: "My_Tool" becomes "my-tool".
func appName(name string) string {
	return strings.Trim(notAppNameChar.ReplaceAllString(strings.ToLower(name), "-"), "-")
}

func (c *CLI) readSecrets(rules map[string][]string) (map[string]string, error) {
	return c.readSecretsAt(c.Dir, rules)
}

func (c *CLI) readSecretsAt(dir string, rules map[string][]string) (map[string]string, error) {
	data, err := os.ReadFile(filepath.Join(dir, ".env"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	secrets := map[string]string{}
	var skipped []string
	// shortcut: no multi-line values and no escapes, add them when a builder's .env needs them.
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "export "))
		name, value, found := strings.Cut(line, "=")
		name, value = strings.TrimSpace(name), strings.TrimSpace(value)
		if !found || name == "" || strings.HasPrefix(name, "#") {
			continue
		}
		if value != "" && (value[0] == '"' || value[0] == '\'') {
			if end := strings.IndexByte(value[1:], value[0]); end >= 0 {
				value = value[1 : end+1]
			}
		} else if comment := strings.Index(value, " #"); comment >= 0 {
			value = strings.TrimSpace(value[:comment])
		}
		if slices.Contains(rules["reserved"], name) || slices.Contains(rules["local_only"], name) {
			skipped = append(skipped, name)
			continue
		}
		secrets[name] = value
	}
	if len(skipped) > 0 {
		fmt.Fprintf(c.Out, "Not sent from .env (Launchd sets these, or they are for your computer only): %s\n", strings.Join(skipped, ", "))
	}
	return secrets, nil
}

func (c *CLI) sendSecrets(token, name string, secrets map[string]string) error {
	if len(secrets) == 0 {
		return nil
	}
	var answer struct {
		Set []string `json:"set"`
	}
	if _, err := c.request(http.MethodPut, "/api/v1/apps/"+url.PathEscape(name)+"/secrets", token, map[string]any{"secrets": secrets}, &answer); err != nil {
		return err
	}
	fmt.Fprintf(c.Out, "Secrets sent from .env: %s\n", strings.Join(answer.Set, ", "))
	return nil
}

func (c *CLI) commit(username string) error {
	if _, err := c.git("rev-parse", "-q", "--verify", "HEAD"); err == nil {
		if found, _ := c.git("rev-list", "-1", "HEAD", "--", dotEnvFiles); found != "" {
			return errors.New("A commit in this folder holds a .env file, and Launchd never pushes .env files. Remove the .env file from the Git history, then deploy again.")
		}
	}
	if _, err := c.git("add", "-A"); err != nil {
		return err
	}
	if _, err := c.git("rm", "-r", "-q", "--cached", "--ignore-unmatch", "--", dotEnvFiles); err != nil {
		return err
	}
	if files, _ := c.git("ls-files"); files == "" {
		return errors.New("This folder has no files to deploy.")
	}
	args := []string{"commit", "-q", "--allow-empty", "-m", "Deploy with Launchd"}
	if _, err := c.git("var", "GIT_AUTHOR_IDENT"); err != nil {
		args = append([]string{"-c", "user.name=" + username, "-c", "user.email=" + username + "@" + c.GitEmailDomain}, args...)
	}
	_, err := c.git(args...)
	return err
}

func (c *CLI) waitForDeploy(token, name string) (appStatus, error) {
	start := time.Now()
	sawBuilding := false
	for time.Since(start) < deployTimeout {
		var status appStatus
		code, err := c.request(http.MethodGet, "/api/v1/apps/"+url.PathEscape(name)+"/status", token, nil, &status)
		switch {
		case errors.Is(err, errNotFound), code == http.StatusBadGateway, code == http.StatusServiceUnavailable:
		case err != nil:
			return status, err
		case status.Deployment.Status == "building", status.Deployment.Status == "":
			sawBuilding = true
		// Until deployer creates the new deployment, the deployment is the one before the push.
		case sawBuilding || time.Since(start) >= c.DeployWait:
			return status, nil
		}
		time.Sleep(c.PollInterval)
	}
	return appStatus{}, fmt.Errorf("The deploy did not finish in %v. Look at the app page on %s.", deployTimeout, c.Public)
}

// forgetGitToken removes the Forgejo token that CLI versions before push tokens stored at login.
func (c *CLI) forgetGitToken(username string) error {
	_, err := gitOutsideRepo("url="+c.Git+"\nusername="+username+"\n\n", "credential", "reject")
	return err
}

func (c *CLI) gitWithPushToken(launchdToken string, args ...string) (string, error) {
	var push struct {
		Name  string `json:"name"`
		Token string `json:"token"`
	}
	if _, err := c.request(http.MethodPost, "/api/v1/push-tokens", launchdToken, nil, &push); err != nil {
		return "", err
	}
	defer c.request(http.MethodDelete, "/api/v1/push-tokens/"+url.PathEscape(push.Name), launchdToken, nil, nil)
	return runGitWith(c.Dir, "", []string{pushTokenVariable + "=" + push.Token}, slices.Concat(pushCredential, args)...)
}

func (c *CLI) remoteURL(username, name string) string {
	remote, _ := url.Parse(c.Git)
	if remote.Scheme == "https" {
		remote.User = url.User(username)
	}
	return remote.JoinPath(username, name+".git").String()
}

func (c *CLI) request(method, path, token string, body, out any) (int, error) {
	var payload io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		payload = bytes.NewReader(data)
	}
	request, err := http.NewRequest(method, c.API+path, payload)
	if err != nil {
		return 0, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := httpClient.Do(request)
	if err != nil {
		return 0, fmt.Errorf("Launchd cannot be reached: %w", err)
	}
	defer response.Body.Close()
	switch {
	case response.StatusCode == http.StatusUnauthorized:
		return response.StatusCode, errLoggedOut
	case response.StatusCode == http.StatusNotFound:
		return response.StatusCode, fmt.Errorf("Launchd answered %s to %s %s: %w", response.Status, method, path, errNotFound)
	case response.StatusCode >= 300:
		var refusal struct {
			Error string `json:"error"`
		}
		if json.NewDecoder(response.Body).Decode(&refusal) == nil && refusal.Error != "" {
			return response.StatusCode, errors.New(refusal.Error)
		}
		return response.StatusCode, fmt.Errorf("Launchd answered %s to %s %s. Try again.", response.Status, method, path)
	}
	if out != nil {
		if err := json.NewDecoder(response.Body).Decode(out); err != nil {
			return response.StatusCode, fmt.Errorf("The answer from Launchd is not valid JSON: %w", err)
		}
	}
	return response.StatusCode, nil
}

func (c *CLI) commitAndPush(cfg config, name string, firstDeploy bool) error {
	if err := c.commit(cfg.Username); err != nil {
		return err
	}
	if firstDeploy {
		if _, err := c.git("remote", "add", "launchd", c.remoteURL(cfg.Username, name)); err != nil {
			return err
		}
	}
	files, err := c.git("ls-files", "-z")
	if err != nil {
		return err
	}
	for _, warning := range dataFileWarnings(strings.Split(files, "\x00")) {
		fmt.Fprintln(c.Out, warning)
	}
	fmt.Fprintf(c.Out, "Sending %s to Launchd.\n", name)
	if _, err := c.gitWithPushToken(cfg.Token, "push", "-q", "launchd", "HEAD:refs/heads/main"); err != nil {
		return fmt.Errorf("Git cannot push the app. If the error is about the login, run golaunchd login.\n%w", err)
	}
	return nil
}

var databaseFileEndings = []string{".sqlite", ".sqlite3", ".db"}

func dataFileWarnings(files []string) []string {
	var warnings []string
	for _, file := range files {
		if slices.Contains(databaseFileEndings, path.Ext(file)) {
			warnings = append(warnings, fmt.Sprintf("This app has a database file outside $DATA_DIR: %s. Its data is lost on each deploy.", file))
		}
	}
	return warnings
}

func (c *CLI) git(args ...string) (string, error) { return runGit(c.Dir, "", args...) }

// gitOutsideRepo runs Git where no repo's own settings, or a broken repo, can change the credential helper.
func gitOutsideRepo(input string, args ...string) (string, error) {
	return runGit(os.TempDir(), input, args...)
}

func runGit(dir, input string, args ...string) (string, error) {
	return runGitWith(dir, input, nil, args...)
}

func runGitWith(dir, input string, env []string, args ...string) (string, error) {
	command := exec.Command("git", args...)
	command.Dir = dir
	command.Env = slices.Concat(os.Environ(), []string{"GIT_TERMINAL_PROMPT=0"}, env)
	command.Stdin = strings.NewReader(input)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	out, err := command.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(string(out)), nil
}

func (c *CLI) configPath() string { return filepath.Join(c.ConfigDir, "config.json") }

func (c *CLI) saveConfig(cfg config) error {
	if err := os.MkdirAll(c.ConfigDir, 0o700); err != nil {
		return err
	}
	if keyring.Set(keychainService, cfg.Username, cfg.Token) == nil {
		cfg.Token = ""
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if err := os.WriteFile(c.configPath(), data, 0o600); err != nil {
		return err
	}
	return os.Chmod(c.configPath(), 0o600)
}

func (c *CLI) loadConfig() (config, error) {
	var cfg config
	data, err := os.ReadFile(c.configPath())
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil || cfg.Token != "" {
		return cfg, err
	}
	cfg.Token, err = keyring.Get(keychainService, cfg.Username)
	return cfg, err
}

func randomString() string {
	random := make([]byte, 32)
	rand.Read(random)
	return base64.RawURLEncoding.EncodeToString(random)
}
