package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"time"
)

const siteURL = "https://site.launchd.eu"

const usage = `Usage:
  golaunchd login                                     Log in to Launchd in the browser.
  golaunchd logout                                    Log this computer out.
  golaunchd deploy [--name <app name>] [--database <sqlite|postgresql|json|none>] [--no-browser]
                                                      Deploy the app in this folder. The default app name is the
                                                      folder name. Use --name when the name is taken. Use --database
                                                      when Launchd cannot find which database the app needs.
                                                      With --no-browser, the browser does not open.
  golaunchd check                                     Check if Launchd can build and start the app in this folder.
                                                      It does not deploy the app, and it needs no login.
  golaunchd logs <app name>                           Show the deploy log and the app log. The app log can show
                                                      a value that the app prints, for example a secret.
  golaunchd info                                      Show the rules for an AI tool that builds an app for Launchd.
  golaunchd mcp                                       Run the MCP server for AI tools.
  golaunchd help                                      Show this text.
`

func main() {
	configDir, err := os.UserConfigDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	claudeDir := os.Getenv("CLAUDE_CONFIG_DIR")
	if claudeDir == "" {
		claudeDir = filepath.Join(home, ".claude")
	}
	stdin, err := os.Stdin.Stat()
	downloads := filepath.Join(home, "Downloads")

	cli := &CLI{
		Site: siteURL, ConfigDir: filepath.Join(configDir, "launchd"), ClaudeDir: claudeDir, Dir: dir, Downloads: downloads,
		In: os.Stdin, Out: os.Stdout, Interactive: err == nil && stdin.Mode()&os.ModeCharDevice != 0,
		OpenBrowser: openBrowser, PollInterval: 3 * time.Second, DeployWait: time.Minute,
	}
	if err := execute(cli, os.Args[1:]); err != nil {
		if !errors.Is(err, errBuildFailed) && !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(1)
	}
}

func execute(cli *CLI, args []string) error {
	if len(args) > 0 {
		if cli.Site != "" && slices.Contains([]string{"login", "logout", "deploy", "check", "logs", "info", "mcp"}, args[0]) {
			if err := cli.loadHosts(); err != nil {
				return err
			}
		}
		switch args[0] {
		case "login":
			return cli.Login()
		case "logout":
			return cli.Logout()
		case "deploy":
			flags := flag.NewFlagSet("deploy", flag.ContinueOnError)
			name := flags.String("name", "", "the app name (default: the folder name)")
			noBrowser := flags.Bool("no-browser", false, "do not open the app page in the browser")
			database := flags.String("database", "", "the database: sqlite, postgresql, json or none")
			if err := flags.Parse(args[1:]); err != nil {
				return err
			}
			cli.Database = *database
			return cli.Deploy(*name, *noBrowser)
		case "check":
			return cli.Check()
		case "logs":
			if len(args) != 2 {
				break
			}
			logs, err := cli.Logs(args[1])
			if err != nil {
				return err
			}
			fmt.Fprint(cli.Out, logs)
			return nil
		case "info":
			fmt.Fprint(cli.Out, cli.downloadTexts())
			return nil
		case "mcp":
			return runMCPServer(cli)
		case "help":
			fmt.Fprint(cli.Out, usage)
			return nil
		}
	}
	fmt.Fprint(os.Stderr, usage)
	return flag.ErrHelp
}

func openBrowser(address string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", address).Start()
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", address).Start()
	default:
		return exec.Command("xdg-open", address).Start()
	}
}
