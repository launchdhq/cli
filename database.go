package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var databaseValues = []string{"sqlite", "postgresql", "json", "none"}

var databaseOptions = []string{"A data file (SQLite)", "A database server (PostgreSQL)", "A notes file (JSON)", "No saved data"}

var (
	launchdTomlDatabase = regexp.MustCompile(`(?m)^\s*database\s*=\s*"([^"]*)"`)
	prismaProvider      = regexp.MustCompile(`datasource\s+\w+\s*\{[^}]*?provider\s*=\s*"(\w+)"`)
	pythonPostgres      = regexp.MustCompile(`(?im)(^|["'\s])(psycopg2-binary|psycopg2|psycopg|asyncpg)(["'\s\[=<>~!;,]|$)`)
	gemPostgres         = regexp.MustCompile(`gem\s+["']pg["']`)
	gemSQLite           = regexp.MustCompile(`gem\s+["']sqlite3["']`)
	serverAppFiles      = []string{"package.json", "Gemfile", "go.mod", "requirements.txt", "pyproject.toml", "Pipfile", "Dockerfile"}
)

// detectDatabase gives "sqlite", "postgresql", "json" or "none". It gives "" when the folder is not clear.
func detectDatabase(dir string) (string, []string, error) {
	read := func(name string) (string, bool) {
		data, err := os.ReadFile(filepath.Join(dir, name))
		return string(data), err == nil
	}
	var checks []string

	if text, ok := read("launchd.toml"); ok {
		if match := launchdTomlDatabase.FindStringSubmatch(text); match != nil {
			if !slices.Contains(databaseValues, match[1]) {
				return "", nil, fmt.Errorf("launchd.toml has database = %q. Use database = \"sqlite\", \"postgresql\", \"json\" or \"none\".", match[1])
			}
			return match[1], append(checks, "launchd.toml: database = "+match[1]), nil
		}
		checks = append(checks, "launchd.toml: has no database line")
	} else {
		checks = append(checks, "launchd.toml: not found")
	}

	if text, ok := read("config/database.yml"); ok {
		if kind := railsProductionKind(text); kind != "" {
			return kind, append(checks, "config/database.yml: production adapter is "+kind), nil
		}
		checks = append(checks, "config/database.yml: production adapter is not SQLite or PostgreSQL")
	} else {
		checks = append(checks, "config/database.yml: not found")
	}

	if text, ok := read("prisma/schema.prisma"); ok {
		if match := prismaProvider.FindStringSubmatch(text); match != nil && (match[1] == "sqlite" || match[1] == "postgresql" || match[1] == "postgres") {
			kind := match[1]
			if kind == "postgres" {
				kind = "postgresql"
			}
			return kind, append(checks, "prisma/schema.prisma: provider is "+kind), nil
		}
		checks = append(checks, "prisma/schema.prisma: provider is not SQLite or PostgreSQL")
	} else {
		checks = append(checks, "prisma/schema.prisma: not found")
	}

	var found, postgres, sqlite []string
	for _, name := range serverAppFiles {
		text, ok := read(name)
		if !ok {
			continue
		}
		found = append(found, name)
		pg, lite := librarySigns(name, text)
		if pg {
			postgres = append(postgres, name)
		}
		if lite {
			sqlite = append(sqlite, name)
		}
	}
	switch {
	case len(found) == 0:
		return "none", append(checks, "No package.json, Gemfile, go.mod, Python list or Dockerfile: this is a static site"), nil
	case len(postgres) > 0 && len(sqlite) > 0:
		return "", append(checks, "PostgreSQL library in "+strings.Join(postgres, ", ")+", and SQLite library in "+strings.Join(sqlite, ", ")), nil
	case len(postgres) > 0:
		return "postgresql", append(checks, "PostgreSQL library in "+strings.Join(postgres, ", ")), nil
	case len(sqlite) > 0:
		return "sqlite", append(checks, "SQLite library in "+strings.Join(sqlite, ", ")), nil
	}
	return "", append(checks, "No PostgreSQL or SQLite library in "+strings.Join(found, ", ")), nil
}

func librarySigns(name, text string) (postgres, sqlite bool) {
	switch name {
	case "package.json":
		var manifest struct {
			Dependencies    map[string]any `json:"dependencies"`
			DevDependencies map[string]any `json:"devDependencies"`
		}
		if json.Unmarshal([]byte(text), &manifest) != nil {
			return
		}
		for _, deps := range []map[string]any{manifest.Dependencies, manifest.DevDependencies} {
			for _, library := range []string{"pg", "postgres"} {
				_, found := deps[library]
				postgres = postgres || found
			}
			for _, library := range []string{"better-sqlite3", "sqlite3"} {
				_, found := deps[library]
				sqlite = sqlite || found
			}
		}
	case "Gemfile":
		return gemPostgres.MatchString(text), gemSQLite.MatchString(text)
	case "go.mod":
		return strings.Contains(text, "github.com/jackc/pgx") || strings.Contains(text, "github.com/lib/pq"),
			strings.Contains(text, "modernc.org/sqlite") || strings.Contains(text, "github.com/mattn/go-sqlite3")
	case "requirements.txt", "pyproject.toml", "Pipfile":
		return pythonPostgres.MatchString(text), false
	}
	return
}

func railsProductionKind(text string) string {
	adapters := map[string]string{}
	var section string
	for _, line := range strings.Split(text, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if line[0] != ' ' && line[0] != '\t' {
			section, _, _ = strings.Cut(strings.TrimSpace(line), ":")
			continue
		}
		if key, value, _ := strings.Cut(strings.TrimSpace(line), ":"); key == "adapter" {
			if _, seen := adapters[section]; !seen {
				adapters[section] = strings.Trim(strings.TrimSpace(value), `"'`)
			}
		}
	}
	adapter, ok := adapters["production"]
	if !ok {
		adapter = adapters["default"]
	}
	switch adapter {
	case "sqlite3":
		return "sqlite"
	case "postgresql", "postgis":
		return "postgresql"
	}
	return ""
}

var errDatabaseNeeded = errors.New("database needed")

type databaseNeededError struct{}

func (databaseNeededError) Error() string {
	return `Launchd cannot find which database this app needs. Ask the user which one fits: "sqlite" (A data file (SQLite)), "postgresql" (A database server (PostgreSQL)), "json" (A notes file (JSON)) or "none" (No saved data). Then call deploy again with database set to that value.`
}

func (databaseNeededError) Is(target error) bool { return target == errDatabaseNeeded }

func (c *CLI) checkZipDatabase() error {
	if done, err := c.writeDatabaseFlag(); done || err != nil {
		return err
	}
	if kind, _, err := detectDatabase(c.Dir); err != nil || kind != "" {
		return err
	}
	return databaseNeededError{}
}

func (c *CLI) writeDatabaseFlag() (bool, error) {
	if c.Database == "" {
		return false, nil
	}
	if !slices.Contains(databaseValues, c.Database) {
		return false, fmt.Errorf("The database %q is not known. Use sqlite, postgresql, json or none.", c.Database)
	}
	return true, c.writeDatabase(c.Database)
}

func (c *CLI) checkDatabase() error {
	if done, err := c.writeDatabaseFlag(); done || err != nil {
		return err
	}
	kind, checks, err := detectDatabase(c.Dir)
	if err != nil || kind != "" {
		return err
	}
	if !c.Interactive {
		return fmt.Errorf("Launchd checked:\n- %s\nLaunchd cannot find which database this app needs. Add launchd.toml with database = \"sqlite\", \"postgresql\", \"json\" or \"none\". Then run golaunchd deploy again. Or run golaunchd deploy --database <value>.", strings.Join(checks, "\n- "))
	}
	fmt.Fprintln(c.Out, "Launchd cannot find which database this app needs. Which one does it use?")
	for i, option := range databaseOptions {
		fmt.Fprintf(c.Out, "  %d. %s\n", i+1, option)
	}
	answers := bufio.NewReader(c.In)
	for {
		fmt.Fprint(c.Out, "Type 1, 2, 3 or 4: ")
		answer, err := answers.ReadString('\n')
		if err != nil && answer == "" {
			return errors.New("No answer was given. Run golaunchd deploy --database <sqlite, postgresql, json or none>.")
		}
		if choice := strings.TrimSpace(answer); len(choice) == 1 && choice[0] >= '1' && choice[0] <= '4' {
			return c.writeDatabase(databaseValues[choice[0]-'1'])
		}
	}
}

func (c *CLI) writeDatabase(kind string) error {
	return os.WriteFile(filepath.Join(c.Dir, "launchd.toml"), []byte("database = \""+kind+"\"\n"), 0o644)
}
