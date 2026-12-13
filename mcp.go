package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type deployArgs struct {
	ZipName  string `json:"zip_name" jsonschema:"The file name of the zip in Downloads, or the full path of the zip."`
	Replace  *bool  `json:"replace,omitempty" jsonschema:"Set to true only after the user says yes to replace the live app."`
	Database string `json:"database,omitempty" jsonschema:"Set only after the user picks a database: sqlite, postgresql, json or none."`
}

type statusArgs struct {
	Name string `json:"name" jsonschema:"The app name that deploy gave."`
}

type checkAppArgs struct {
	Paths []string          `json:"paths" jsonschema:"The path of each file of the app, from the top folder of the app. Examples: index.html, src/server.js. At most 5,000 paths."`
	Files map[string]string `json:"files,omitempty" jsonschema:"The content of package.json, if the app has this file. The key is the path, and the value is the content."`
}

type askLaunchdArgs struct {
	Question string `json:"question" jsonschema:"One question in English, with at most 500 characters."`
}

func runMCPServer(cli *CLI) error {
	return newMCPServer(cli).Run(context.Background(), &mcp.StdioTransport{})
}

func newMCPServer(cli *CLI) *mcp.Server {
	instructions, err := os.ReadFile(filepath.Join(cli.ConfigDir, "ai-instructions.md"))
	if err != nil {
		instructions = []byte(textsFallback(cli.Public))
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "golaunchd"}, &mcp.ServerOptions{Instructions: string(instructions)})
	registerMCPTools(server, cli)
	return server
}

func registerMCPTools(server *mcp.Server, cli *CLI) {
	mcp.AddTool(server,
		&mcp.Tool{
			Name:        "deploy",
			Description: "Use when the user wants to put an app live on Launchd. Launchd builds the app on its servers. Do not build or run the app on this computer.",
		},
		func(ctx context.Context, req *mcp.CallToolRequest, args deployArgs) (*mcp.CallToolResult, any, error) {
			return mcpDeploy(cli, args)
		},
	)
	mcp.AddTool(server,
		&mcp.Tool{
			Name: "check_app",
			Description: "Check if Launchd can build and start an app. This tool does not deploy the app. " +
				"Call it while you build the app, and call it again before you deploy. " +
				"It gives each problem that Launchd found, with the cause and the fix. " +
				"It reads only the file paths and package.json, so it cannot find all problems.",
		},
		func(ctx context.Context, req *mcp.CallToolRequest, args checkAppArgs) (*mcp.CallToolResult, any, error) {
			text, err := cli.appProblems(args.Paths, args.Files)
			if err != nil {
				return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}, IsError: true}, nil, nil
			}
			if text == "" {
				text = noProblems
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
		},
	)
	mcp.AddTool(server,
		&mcp.Tool{
			Name: "ask_launchd",
			Description: "Ask Launchd a question about how to build an app for Launchd. Examples: \"Can the app send email?\", " +
				"\"Where do I keep uploaded files?\". The tool gives at most 3 short answers from the Launchd rules. " +
				"Call it when you are not sure what Launchd can do. Call it before you choose how to build a part of the app.",
		},
		func(ctx context.Context, req *mcp.CallToolRequest, args askLaunchdArgs) (*mcp.CallToolResult, any, error) {
			var answer struct {
				Answer string `json:"answer"`
			}
			status, err := cli.request(http.MethodGet, "/api/v1/answers?q="+url.QueryEscape(args.Question), "", nil, &answer)
			if status == http.StatusUnprocessableEntity {
				err = errors.New("Launchd refused the question. Send one question of 1 to 500 characters.")
			}
			if err != nil {
				return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}, IsError: true}, nil, nil
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: answer.Answer}}}, nil, nil
		},
	)
	mcp.AddTool(server,
		&mcp.Tool{
			Name: "logs",
			Description: "Shows the logs of a Launchd app. The deploy log has all the lines of the last deploy, also while Launchd builds the app. " +
				"The app log has the last 100 lines that the app printed. " +
				"The app log can show a value that the app prints, for example a secret. Do not write such a value in your reply.",
		},
		func(ctx context.Context, req *mcp.CallToolRequest, args statusArgs) (*mcp.CallToolResult, any, error) {
			return mcpLogs(cli, args)
		},
	)
	mcp.AddTool(server,
		&mcp.Tool{
			Name:        "status",
			Description: "Shows the deployment status of a Launchd app: building, deployed or deployment failed. When the deployment failed, it shows the reason: the last lines of the build log, or why the app does not start. After the first health check, it also shows if the app answers now, and the reason when the app does not answer.",
		},
		func(ctx context.Context, req *mcp.CallToolRequest, args statusArgs) (*mcp.CallToolResult, any, error) {
			return mcpStatus(cli, args)
		},
	)
}

func mcpDeploy(cli *CLI, args deployArgs) (*mcp.CallToolResult, any, error) {
	out := &bytes.Buffer{}
	mc := cliForMCP(cli, out)
	mc.Database = args.Database

	replace := false
	if args.Replace != nil {
		replace = *args.Replace
	}
	name, err := mc.DeployZip(args.ZipName, replace)
	if errors.Is(err, errLoggedOut) {
		if loginErr := mc.Login(); loginErr != nil {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: loginErr.Error()}}, IsError: true}, nil, nil
		}
		name, err = mc.DeployZip(args.ZipName, replace)
	}
	if errors.Is(err, errReplaceNeeded) || errors.Is(err, errDatabaseNeeded) {
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}, nil, nil
	}
	if err != nil {
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}, IsError: true}, nil, nil
	}

	text := out.String()
	if text != "" {
		text += "\n"
	}
	text += "The build started. Call status with the app name " + name + " to see when it is deployed."
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
}

func mcpStatus(cli *CLI, args statusArgs) (*mcp.CallToolResult, any, error) {
	out := &bytes.Buffer{}
	mc := cliForMCP(cli, out)

	status, err := mc.Status(args.Name)
	if errors.Is(err, errLoggedOut) {
		if loginErr := mc.Login(); loginErr != nil {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: loginErr.Error()}}, IsError: true}, nil, nil
		}
		status, err = mc.Status(args.Name)
	}
	if err != nil {
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}, IsError: true}, nil, nil
	}

	text := fmt.Sprintf("App %s: %s.", args.Name, status.Deployment.Status)
	switch status.Deployment.Status {
	case "succeeded":
		text = fmt.Sprintf("App %s: deployed at https://%s.", args.Name, status.Host)
	case "failed":
		text = fmt.Sprintf("App %s: deployment failed.", args.Name)
		if status.Deployment.LogTail != "" {
			text += "\n" + status.Deployment.LogTail
		}
	case "":
		text = fmt.Sprintf("App %s: Launchd has no deployment of this app.", args.Name)
	}
	switch status.Health.Status {
	case "up":
		text += "\nThe app answers now."
	case "down":
		text += "\nThe app does not answer now. The reason:\n" + status.Health.Reason
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
}

func mcpLogs(cli *CLI, args statusArgs) (*mcp.CallToolResult, any, error) {
	mc := cliForMCP(cli, &bytes.Buffer{})

	logs, err := mc.Logs(args.Name)
	if errors.Is(err, errLoggedOut) {
		if loginErr := mc.Login(); loginErr != nil {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: loginErr.Error()}}, IsError: true}, nil, nil
		}
		logs, err = mc.Logs(args.Name)
	}
	if err != nil {
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}, IsError: true}, nil, nil
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: logs.String()}}}, nil, nil
}

func cliForMCP(cli *CLI, out io.Writer) *CLI {
	return &CLI{
		Site: cli.Site, API: cli.API, Git: cli.Git, Public: cli.Public, GitEmailDomain: cli.GitEmailDomain,
		ConfigDir: cli.ConfigDir, ClaudeDir: cli.ClaudeDir,
		Dir: cli.Dir, Downloads: cli.Downloads,
		In: cli.In, Out: out,
		Interactive:  false,
		OpenBrowser:  cli.OpenBrowser,
		PollInterval: cli.PollInterval, DeployWait: cli.DeployWait,
	}
}
