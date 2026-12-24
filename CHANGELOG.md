# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.11.2] - 2026-12-24
### Changed
- Bump github.com/zalando/go-keyring from 0.2.8 to 0.2.9 in the go group

## [0.11.1] - 2026-12-17
### Changed
- The message for a person with no personal organization says `--org <organization>` in place of `--org <company>`.
- Say organization in place of company

## [0.11.0] - 2026-12-17
### Added
- `golaunchd deploy --org <organization>` deploys an app into a company.
- `golaunchd logs --org <organization> <app name>` shows the logs of an app of a company.
- After an app moved to a company, `golaunchd deploy --org <organization>` in the old folder deploys to the new place.
- A person with no personal organization can deploy with `--org`.
### Changed
- Each push uses a Git token that opens only the repo of that app.
- The link to the app page has the organization in it: `/apps/<organization>/<app name>`.

## [0.10.0] - 2026-12-16
### Removed
- The Claude desktop extension (`launchd-darwin.mcpb` and `launchd-windows.mcpb`). Use the Launchd connector: https://golaunchd.tech/build-your-app-with-ai.
- The command `golaunchd mcp`.

## [0.9.0] - 2026-12-15
### Added
- `golaunchd info` prints the live rules for AI tools from `hub`. When `hub` does not answer in 5 seconds, it prints a link to the rules.
### Changed
- The Claude skill tells Claude to run `golaunchd info`. To update an old skill, run `golaunchd login` one time.
- `golaunchd mcp` downloads its MCP instructions from `hub` at each start.
- `golaunchd help` prints to stdout and exits with status 0. The help text says when to use each option of `golaunchd deploy`.
- The `ask_launchd` description says that the tool gives sections of the rules.
### Removed
- `golaunchd login` no longer writes `ai-instructions.md`.

## [0.8.0] - 2026-12-14
### Changed
- `golaunchd deploy` and the MCP `deploy` tool ask `hub` for a Forgejo token for each push and delete it after the push.
- `golaunchd login` stores the `launchd` token in the system keychain. Without a keychain, the token stays in `config.json`.
### Removed
- `golaunchd login` no longer stores a Forgejo token in the Git credential store and no longer sets the `store` helper.
### Security
- No Forgejo token stays on the builder's computer. Login and logout remove a token that an older version stored.
- Merge and release right after the `launchdhq/hub` PR `git-access-push-tokens` is live.
- No test pushed to a real HTTPS Forgejo. A test checks that the push-token credential helper gives the token to Git and that a `store` helper saves nothing.

## [0.7.1] - 2026-12-13
### Changed
- `golaunchd` calls the `hub` API on `/api/v1/` (`launchdhq/hub` #190). A CLI or Claude desktop extension older than this release gets `404` from `hub`, also at login. Update it.
- Merge and deploy the `hub` PR for #190 first.
- Call the hub API on /api/v1

## [0.7.0] - 2026-12-13
### Changed
- `golaunchd` reads the `hub`, `auth` and Git hosts from `site.launchd.eu`, so a move of these hosts needs no CLI update.
- The Claude bundle gives `info@golaunchd.tech` as its contact address.

## [0.6.1] - 2026-12-12
### Changed
- The install message is "Next step, run: golaunchd login", and "Next step, open a new terminal and run: golaunchd login".
- Same change in `install.sh` and `install.ps1`.
- Changed test: `test/install_test.sh` checked the old text "Next step: run golaunchd login". It now checks the new text.

## [0.6.0] - 2026-12-12
### Changed
- Sign in on `auth.golaunchd.tech`, and link to `hub.golaunchd.tech` in the AI texts.
- `authURL`, `gitURL` and `hubURL` in `main.go` hold the hosts. `git.launchd.eu` stays.
- The MCP bundle points to `golaunchd.tech` and `golaunchd.tech/privacy`.
- Changed tests: two tests held the old `hub.launchd.eu` link. They now compare with `textsFallback`.

## [0.5.0] - 2026-12-10
### Added
- Weekly Dependabot updates for Go modules: group `go` for minor and patch, group `go-major` for major.
- Go security updates: group `go-security` for minor and patch, group `go-security-major` for major.
- Weekly Dependabot updates for GitHub Actions.
### Changed
- Bump actions/checkout from 4 to 7
- Bump actions/setup-go from 5 to 7
- Bump github.com/modelcontextprotocol/go-sdk from 1.8.0 to 1.9.0 in the go group
- Read the deployment status and the health status
### Fixed
- Remove the accidental v1.0.0 release from the changelog.
- Dependabot pull requests no longer get a patch, minor or major release label.

## [0.4.4] - 2026-12-07
### Added
- The MCP tool `ask_launchd` takes one question about the Launchd rules, and gives at most 3 short answers from `hub`. It needs no login.
- The tool calls `GET /api/answers?q=` on `hub`. The `launchdhq/hub` PR of the same name adds that address, so merge that PR first.
- When `hub` answers `422`, the tool gives the error "Launchd refused the question. Send one question of 1 to 500 characters."
- `mcpb/manifest.json` and `README.md` name the new tool.
- The tool description is equal to the description of the `hub` tool.
- The question goes into the query with `url.QueryEscape`. The test sends a question with `&`.

## [0.4.3] - 2026-12-07
### Added
- `golaunchd check` checks if Launchd can build the app in the current folder and run it. It needs no login, and it deploys nothing.
- The `check_app` tool of `golaunchd mcp` does the same check for the file paths and the `package.json` content that the AI sends.
- Both call `POST /api/app-checks`, which is live on `hub`.
- In a folder with no Git repo, `golaunchd check` reads the top folder and the `public` folder directly. It makes no repo.
- With a problem, `golaunchd check` prints the problem to stderr and exits with status 1. In an empty folder, it says that the folder has no files.
- A problem is a normal result of the `check_app` tool. Only a refused call or a network error is a tool error.
- The AI instructions and `mcpb/manifest.json` name the command and the tool.

## [0.4.2] - 2026-12-07
### Added
- `golaunchd deploy` and the MCP `deploy` tool check the app before the push. With a problem, they print what Launchd found, why the app fails and how to fix it, and they do not push.
- Merge and deploy `launchdhq/hub` #153 first. Without `POST /api/app-checks`, each deploy stops with a `404` error.
- `checkApp` sends the file names of the top folder, one file name of the `public` folder, and the content of `package.json`. The check in `hub` reads no other path, so a large repo stays under the limit of 5,000 paths.
- The check needs no token.
- In `DeployZip`, `git init` now comes before the database question, because the check lists the files with `git ls-files`.

## [0.4.1] - 2026-12-07
### Added
- `golaunchd logs <app name>` prints all the lines of the last deploy, and the last 100 lines that the app printed.
- The Claude desktop extension has a `logs` tool that gives the same text.
- The help text, the tool description and `ai-instructions.md` say that the app log can show a secret that the app prints.
- An app that the builder does not own gives "You have no app with the name <name>."
### Changed
- The `logs` tool, the help text, the extension manifest and `ai-instructions.md` name the deploy log and the app log before they use the names.
- The AI gets one clear instruction for a value that the app prints: "Do not write such a value in your reply."

## [0.4.0] - 2026-12-01
### Changed
- The `launchd` skill description is now "Use when the user wants to build, plan, change or install a web app, or put it on Launchd." Before, the skill fired only on a deploy.
- `SKILL.md` and `ai-instructions.md` hold the `golaunchd` commands, then the text from `https://hub.launchd.eu/ai/build-your-app.txt`.
- When `hub` does not answer, the files get the line "Before you plan or change an app, read https://hub.launchd.eu/llms.txt." The login still succeeds.
- `golaunchd mcp` sends `ai-instructions.md` as its MCP instructions, so Claude desktop gets the rules. With no file, it sends the `llms.txt` line.
- Part of `launchdhq/infra` #115 (Task 4 of the AI builder guide plan). It needs `launchdhq/hub` #112, which is live.
- Changed test: `TestLoginUpdatesAnExistingSkill` compared `SKILL.md` with the removed constant `skillFile`. It now expects the front matter, the commands, then the downloaded text.
- New tests: `TestLoginWritesTheTextsIntoTheSkill`, `TestLoginWritesTheSkillWhenTheTextsFail`, `TestMCPSendsTheTextAsInstructions`, `TestMCPSendsTheLlmsLineWithoutAnInstructionsFile`.
- `aiInstructions` now says "If you can run commands on the builder's computer, use these commands:" in place of "Run these commands in a terminal:" (`cli.go:35`). This text is the first part of the MCP instructions, and Claude desktop has no terminal. New test: `TestAIInstructionsRunTheCommandsOnlyOnTheBuildersComputer`.
- The `minor` label makes a release.

## [0.3.0] - 2026-11-29
### Changed
- The install URLs and the Go module path use `launchdhq/cli`. The old `waywho/launchd-cli` URLs still redirect.
- The README and `AGENTS.md` titles say `cli`, and the README plan link points to `plans/launchdhq`.
- The app page links point to `https://hub.launchd.eu/apps`.
- A non-2xx answer with a JSON `error` shows that text, not "Launchd answered 403 Forbidden to GET ... Try again."
- The change is in `request` (`cli.go`), so it applies to every endpoint, not only `/api/apps/available`. 401 and 404 and a body with no `error` keep their old messages.
- Ask which database the app needs before the deploy
- `golaunchd login` prints "You are logged in as <email> (username: <username>)." When Launchd sends no email address, it prints the old "You are logged in as <username>."
- Needs `launchdhq/hub` #113 for the email address. Without it, the old text stays.
- The `minor` label makes a release. That release also ships #26 (the server error text for a refused app name), which has no release yet. The latest release is v0.2.5.
- New tests: `TestLoginPrintsTheEmailAddress` and `TestLoginWithoutAnEmailAddressPrintsTheUsername`.

## [0.2.5] - 2026-11-08
### Changed
- `golaunchd deploy` prints "Deploy failed" with the reason: the last lines of the build log, or why the app does not run.
- The MCP `status` tool description says that a failed status gives the reason.
- `deployer` PR #32 adds a failed status for an app that does not run after a good build.
- `TestDeployPrintsDeployFailedWithTheReason` replaces `TestDeployPrintsBuildFailedWithLogTail` and keeps its browser check.
- Check the text in `cli.go`, `mcp.go` and `README.md`.

## [0.2.4] - 2026-11-07
### Added
- The AI instructions say to keep SQLite files and uploaded files in `$DATA_DIR`.
- The AI instructions say that a Dockerfile with a non-root `USER` must create `/data` and give it to that user.
- `golaunchd deploy` and the MCP `deploy` tool print a warning for each `.sqlite`, `.sqlite3` or `.db` file in the deploy. The push still runs.
### Changed
- The README says how to invite people to an app.
- `golaunchd login` updates an existing Launchd skill file, so a builder gets the new AI instructions.

## [0.2.3] - 2026-11-06
### Changed
- The MCP tools give the app address, and the replace question no longer shows as a failure.
### Fixed
- A script from a zip with no execute bit gets the execute bit.

## [0.2.2] - 2026-11-06
### Changed
- `golaunchd deploy` opens the live app after a deploy, not the app page.

## [0.2.1] - 2026-11-06
### Changed
- The Claude desktop extension shows a longer description, the website, the privacy policy and a support address.

## [0.2.0] - 2026-11-05
### Added
- Add `AGENTS.md` with the rule that each PR description has a changelog heading.
- Deploy an app from a zip in Downloads. A zip that has the name of a live app deploys only after the user says yes to the replace.
- `golaunchd mcp` runs an MCP server over stdio with `deploy` and `status` tools
- Each release attaches the Claude desktop extension `launchd-darwin.mcpb` (signed and notarized) and `launchd-windows.mcpb`.
- The `release` job passes `released` and `tag` up as job outputs. The `mcpb` job runs only when `released` is `true`.
- The certificate import: a temp keychain in `$RUNNER_TEMP`, `security import -T /usr/bin/codesign`, then `set-key-partition-list`. `security find-identity` must show one "Developer ID Application" identity, because `codesign --sign` matches on that name.
- `pack-mcpb.sh` signs only when the workflow gives it `CODESIGN_IDENTITY`. It runs `codesign --options runtime --timestamp`, zips the binary with `ditto`, and runs `notarytool submit --wait`. It fails unless the JSON status is `Accepted`.
- The secrets go to steps only through `env`. No step prints them.
- The extension needs `golaunchd mcp` (Task 9, branch `mcp`). Merge that PR first, or the extension starts a binary with no `mcp` command.
- Not tested on GitHub: the signing and notarization run only on a merge with a label. The local `./build.sh && ./pack-mcpb.sh` makes both files, and `mcpb pack` checks the manifest against its schema.
### Changed
- Unpack a zip with size and path checks
- Write the Launchd skill after the builder says yes
- The README documents `golaunchd mcp` and the Claude desktop install.

## [0.1.0] - 2026-11-04
### Changed
- Release from a labelled PR with pr-to-release

[Unreleased]: https://github.com/launchdhq/cli/compare/v0.11.2...HEAD
[0.11.2]: https://github.com/launchdhq/cli/compare/v0.11.1...v0.11.2
[0.11.1]: https://github.com/launchdhq/cli/compare/v0.11.0...v0.11.1
[0.11.0]: https://github.com/launchdhq/cli/compare/v0.10.0...v0.11.0
[0.10.0]: https://github.com/launchdhq/cli/compare/v0.9.0...v0.10.0
[0.9.0]: https://github.com/launchdhq/cli/compare/v0.8.0...v0.9.0
[0.8.0]: https://github.com/launchdhq/cli/compare/v0.7.1...v0.8.0
[0.7.1]: https://github.com/launchdhq/cli/compare/v0.7.0...v0.7.1
[0.7.0]: https://github.com/launchdhq/cli/compare/v0.6.1...v0.7.0
[0.6.1]: https://github.com/launchdhq/cli/compare/v0.6.0...v0.6.1
[0.6.0]: https://github.com/launchdhq/cli/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/launchdhq/cli/compare/v0.4.4...v0.5.0
[0.4.4]: https://github.com/launchdhq/cli/compare/v0.4.3...v0.4.4
[0.4.3]: https://github.com/launchdhq/cli/compare/v0.4.2...v0.4.3
[0.4.2]: https://github.com/launchdhq/cli/compare/v0.4.1...v0.4.2
[0.4.1]: https://github.com/launchdhq/cli/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/launchdhq/cli/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/launchdhq/cli/compare/v0.2.5...v0.3.0
[0.2.5]: https://github.com/launchdhq/cli/compare/v0.2.4...v0.2.5
[0.2.4]: https://github.com/launchdhq/cli/compare/v0.2.3...v0.2.4
[0.2.3]: https://github.com/launchdhq/cli/compare/v0.2.2...v0.2.3
[0.2.2]: https://github.com/launchdhq/cli/compare/v0.2.1...v0.2.2
[0.2.1]: https://github.com/launchdhq/cli/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/launchdhq/cli/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/launchdhq/cli/releases/tag/v0.1.0
