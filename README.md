# cli

The `golaunchd` command: `login`, `logout`, `deploy` and `mcp`. Plan: Task 19 in `~/Documents/src/plans/launchdhq/week1-demo/plan.md`.

The command is not called `launchd`, because macOS has its own `/sbin/launchd`, and `/sbin` comes before `~/.local/bin` in the `PATH`.

## Install

The install scripts download the newest binary from the GitHub releases of this repo.

- macOS and Linux: `curl -fsSL https://github.com/launchdhq/cli/releases/latest/download/install.sh | sh`. It puts `golaunchd` in `~/.local/bin`. The user does no manual step:
  - When the user can write to `/usr/local/bin`, the script adds a link to `golaunchd` there.
  - Else it adds `export PATH="$HOME/.local/bin:$PATH"` to `~/.zshenv`. On Linux, it also adds the line to `~/.profile` and `~/.bashrc` when they exist. It adds the line only once and never uses `sudo`.
  - Then it checks that a new `zsh -c` (or `sh -c`) finds `golaunchd`, and prints the next step.
- Windows (PowerShell): `irm https://github.com/launchdhq/cli/releases/latest/download/install.ps1 | iex`. It puts `golaunchd.exe` in `%LOCALAPPDATA%\Programs\golaunchd` and adds that folder to the user `Path`. Then it checks that a new PowerShell process finds `golaunchd`, and prints the next step.
- Claude desktop on macOS: download https://github.com/launchdhq/cli/releases/latest/download/launchd-darwin.mcpb and open the file. Claude desktop installs the extension. Then tell Claude in a chat: put my app on Launchd. On Windows, the file is `launchd-windows.mcpb`.

## Release

Add the label `major`, `minor` or `patch` to a PR. Its merge makes the release.

## Commands

`golaunchd` has one fixed address: `siteURL` in `main.go` (`https://site.launchd.eu`). Before each command, it reads the `hub`, `auth` and Git URLs and the Git email domain from `GET /api/v1/cli/config` on that host. It keeps them for one day in `<user config folder>/launchd/hosts.json`. When the site does not answer, it uses an older `hosts.json`. Without that file, the command stops with an error. A move of `hub`, `auth` or Git then needs no CLI release.

- `golaunchd login` opens the browser on the `auth` host. It stores the `launchd` token in the system keychain (macOS Keychain, Windows Credential Manager, Linux Secret Service) under the service `golaunchd`, and the username in `<user config folder>/launchd/config.json` (mode `600`). When the computer has no keychain, for example a server, the token goes into `config.json`. It stores no Forgejo token. It removes a Forgejo token that an older version stored in the Git credential store. When the user says yes on the login page, or `skills/launchd/SKILL.md` exists in the Claude folder (`$CLAUDE_CONFIG_DIR`, else `~/.claude`), login writes that Claude skill. The skill tells Claude to run `golaunchd info`. It holds no copy of the rules.
- `golaunchd logout` deletes the `launchd` token on `hub` and on this computer. It also removes an old Forgejo token from the Git credential store.
- `golaunchd deploy [--name <app name>] [--no-browser]` runs in the app folder:
  1. It asks `hub` if the app can start (`POST /api/v1/app-checks`). It sends the file names of the top folder, one file name of the `public` folder, and the content of `package.json`. When `hub` finds a problem, the command prints what Launchd found, why the app fails and how to fix it, and it does not push. The `deploy` tool of `golaunchd mcp` does the same check.
  2. On the first deploy, it checks that the app name is free. The default name is the folder name, in lowercase, with `-` for other characters. It adds the Git remote `launchd` and leaves other remotes alone.
  3. It commits all files that `.gitignore` allows, but never a `.env` file. It stops when an earlier commit holds a `.env` file.
  4. It sends the `.env` values, except the names in `env_rules`, and prints only the names. When `deployer` has no app record before the push, the values arrive after the build started. Run `golaunchd deploy` again to use them.
  5. It asks `hub` for a Forgejo token for this push only (`POST /api/v1/push-tokens`). Git gets the token from an environment variable, and no credential helper saves it. After the push, also after a failed push, the command deletes the token (`DELETE /api/v1/push-tokens/<name>`). The `deploy` tool of `golaunchd mcp` does the same for its fetch and its push.
  6. It pushes to `main`, waits for the newest deployment to finish, and prints the app address or "Deployment failed" with the reason: the last lines of the build log, or why the app does not start. When the app is deployed, it opens the app address, and prints the app page `<hub>/apps/<app name>` for invitations.
- `golaunchd info` prints the rules for an AI tool that builds an app for Launchd. It downloads them from `<hub>/ai/build-your-app.txt` each time. When `hub` does not answer in 5 seconds, it prints a line that points to `<hub>/llms.txt`. It needs no login.
- `golaunchd help` prints the list of commands.
- `golaunchd mcp` runs an MCP server over stdio for AI tools. At each start, it sends the text of `golaunchd info` as its MCP instructions. It has five tools:
  - `deploy` takes a zip from Downloads, or a full path, and pushes it. When the app name is taken, it asks before a replace.
  - `status` shows the deployment status of an app: building, deployed or deployment failed. After the first health check, it also shows if the app answers now, with the reason when it does not.
  - `logs` gives the same text as `golaunchd logs`.
  - `check_app` takes the file paths of an app and the content of `package.json`, and gives the problems that `hub` finds. It deploys nothing.
  - `ask_launchd` takes one question about the Launchd rules, and gives the sections of the rules that match, from `hub` (`GET /api/v1/answers?q=`). It needs no login.
- `golaunchd check` runs the same check on the app folder, with no login and no deploy. It sends what step 1 of `golaunchd deploy` sends. In a folder with no Git repo, it reads the top folder and the `public` folder directly. With a problem, it prints the problem and exits with status 1.
- `golaunchd logs <app name>` prints the deploy log, with all the lines of the last deploy, also while it builds. Then it prints the app log: the last 100 lines that the app printed. The app log can show a secret that the app prints.

`golaunchd` has no command to invite people. To invite a person, open `<hub>/apps/<app name>`, type the email address, and click **Invite**. The person gets an email with the app address.

## Development

- Test: `go test ./...`. The tests use a fake `launchd` API and local bare Git repos. No test calls the real server.
- Installer test: `sh test/install_test.sh`. It builds `golaunchd` and runs `install.sh` with a temp `HOME`. `GOLAUNCHD_DOWNLOAD_URL` sets the download address, and `GOLAUNCHD_LINK_DIR` sets the link folder.
- Lint: `gofmt -l .` (no output) and `go vet ./...`.
- Build: `./build.sh` puts the five binaries in `dist/`.
- Claude desktop extension: `./pack-mcpb.sh [version]` runs after `./build.sh`. It makes one universal macOS binary with `lipo`, and packs `dist/launchd-darwin.mcpb` and `dist/launchd-windows.mcpb` from `mcpb/manifest.json`. The extension runs `golaunchd mcp`. On a local run, the macOS binary is not signed.
- Release: merge a labelled PR. The workflow `release.yml` makes the release, then attaches the binaries and both install scripts. Then the job `mcpb` signs and notarizes the macOS binary on `macos-latest`, and attaches both `.mcpb` files. It uses the secrets `MACOS_CERT_P12`, `MACOS_CERT_PASSWORD`, `NOTARY_KEY`, `NOTARY_KEY_ID` and `NOTARY_ISSUER_ID`.
