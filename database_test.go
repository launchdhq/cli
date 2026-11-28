package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDetectDatabase(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"launchd.toml wins over the lists", map[string]string{"launchd.toml": "database = \"json\"\n", "package.json": `{"dependencies":{"pg":"1"}}`}, "json"},
		{"launchd.toml none", map[string]string{"launchd.toml": "database = \"none\"\n", "Gemfile": "gem 'pg'"}, "none"},
		{"launchd.toml sqlite", map[string]string{"launchd.toml": "database = \"sqlite\"\n", "Gemfile": "gem 'pg'"}, "sqlite"},
		{"launchd.toml postgresql", map[string]string{"launchd.toml": "database = \"postgresql\"\n", "Gemfile": "gem 'sqlite3'"}, "postgresql"},
		{"rails production postgresql", map[string]string{"Gemfile": "gem 'sqlite3'", "config/database.yml": "default: &default\n  adapter: sqlite3\nproduction:\n  <<: *default\n  adapter: postgresql\n"}, "postgresql"},
		{"rails production sqlite from default", map[string]string{"Gemfile": "gem 'pg'", "config/database.yml": "default: &default\n  adapter: sqlite3\nproduction:\n  <<: *default\n  database: x\n"}, "sqlite"},
		{"rails development adapter is ignored", map[string]string{"Gemfile": "", "config/database.yml": "development:\n  adapter: sqlite3\nproduction:\n  adapter: postgresql\n"}, "postgresql"},
		{"prisma postgresql", map[string]string{"package.json": "{}", "prisma/schema.prisma": "datasource db {\n  provider = \"postgresql\"\n  url = env(\"DATABASE_URL\")\n}\n"}, "postgresql"},
		{"prisma sqlite", map[string]string{"package.json": "{}", "prisma/schema.prisma": "datasource db {\n  provider = \"sqlite\"\n  url = \"file:./dev.db\"\n}\n"}, "sqlite"},
		{"npm pg", map[string]string{"package.json": `{"dependencies":{"pg":"8"}}`}, "postgresql"},
		{"npm postgres", map[string]string{"package.json": `{"devDependencies":{"postgres":"3"}}`}, "postgresql"},
		{"npm better-sqlite3", map[string]string{"package.json": `{"dependencies":{"better-sqlite3":"9"}}`}, "sqlite"},
		{"npm sqlite3", map[string]string{"package.json": `{"dependencies":{"sqlite3":"5"}}`}, "sqlite"},
		{"python psycopg2-binary", map[string]string{"requirements.txt": "flask==3\npsycopg2-binary==2.9\n"}, "postgresql"},
		{"python asyncpg in pyproject", map[string]string{"pyproject.toml": "[project]\ndependencies = [\"asyncpg>=0.29\"]\n"}, "postgresql"},
		{"python psycopg in Pipfile", map[string]string{"Pipfile": "[packages]\npsycopg = \"*\"\n"}, "postgresql"},
		{"gemfile pg", map[string]string{"Gemfile": "gem \"pg\", \"~> 1.1\"\n"}, "postgresql"},
		{"gemfile sqlite3", map[string]string{"Gemfile": "gem 'sqlite3', '>= 2'\n"}, "sqlite"},
		{"go pgx", map[string]string{"go.mod": "module x\nrequire github.com/jackc/pgx/v5 v5.0.0\n"}, "postgresql"},
		{"go lib/pq", map[string]string{"go.mod": "module x\nrequire github.com/lib/pq v1.0.0\n"}, "postgresql"},
		{"go modernc sqlite", map[string]string{"go.mod": "module x\nrequire modernc.org/sqlite v1.0.0\n"}, "sqlite"},
		{"go mattn sqlite", map[string]string{"go.mod": "module x\nrequire github.com/mattn/go-sqlite3 v1.0.0\n"}, "sqlite"},
		{"both signs are not clear", map[string]string{"package.json": `{"dependencies":{"pg":"8","better-sqlite3":"9"}}`}, ""},
		{"server app with no sign is not clear", map[string]string{"package.json": `{"dependencies":{"express":"4"}}`}, ""},
		{"Dockerfile with no sign is not clear", map[string]string{"Dockerfile": "FROM nginx"}, ""},
		{"static site is clear", map[string]string{"index.html": "<p>hi</p>"}, "none"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFiles(t, dir, c.files)
			got, checks, err := detectDatabase(dir)
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
			if len(checks) == 0 {
				t.Error("no checks listed")
			}
		})
	}
}

func TestDetectDatabaseRefusesAnUnknownValueInTheFile(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"launchd.toml": "database = \"mysql\"\n"})

	if _, _, err := detectDatabase(dir); err == nil || !strings.Contains(err.Error(), "mysql") {
		t.Fatalf("got %v", err)
	}
}

func TestDeployAsksWhichDatabaseAndWritesLaunchdToml(t *testing.T) {
	env := newDeployEnv(t, "crm")
	env.cli.Interactive = true
	env.cli.In = strings.NewReader("7\n2\n")
	writeFiles(t, env.appDir, map[string]string{"package.json": `{"dependencies":{"express":"4"}}`})

	if err := env.cli.Deploy("", true); err != nil {
		t.Fatalf("%v\n%s", err, env.out)
	}

	for _, option := range []string{"A data file (SQLite)", "A database server (PostgreSQL)", "A notes file (JSON)", "No saved data"} {
		if !strings.Contains(env.out.String(), option) {
			t.Errorf("output has no option %q:\n%s", option, env.out)
		}
	}
	written, _ := os.ReadFile(filepath.Join(env.appDir, "launchd.toml"))
	if string(written) != "database = \"postgresql\"\n" {
		t.Errorf("launchd.toml is %q", written)
	}
	if files := env.pushedFiles(t, "crm"); !slices.Contains(files, "launchd.toml") {
		t.Errorf("pushed %v", files)
	}
}

func TestDeployAsksNothingWhenLaunchdTomlHasAValue(t *testing.T) {
	env := newDeployEnv(t, "crm")
	env.cli.Interactive = true
	writeFiles(t, env.appDir, map[string]string{"package.json": "{}", "launchd.toml": "database = \"none\"\n"})

	if err := env.cli.Deploy("", true); err != nil {
		t.Fatalf("%v\n%s", err, env.out)
	}

	if strings.Contains(env.out.String(), "SQLite") {
		t.Errorf("the CLI asked:\n%s", env.out)
	}
}

func TestDeployAsksNothingForAStaticSite(t *testing.T) {
	env := newDeployEnv(t, "crm")
	env.cli.Interactive = true
	writeFiles(t, env.appDir, map[string]string{"index.html": "hi"})

	if err := env.cli.Deploy("", true); err != nil {
		t.Fatalf("%v\n%s", err, env.out)
	}

	if _, err := os.Stat(filepath.Join(env.appDir, "launchd.toml")); !os.IsNotExist(err) {
		t.Errorf("launchd.toml exists: %v", err)
	}
}

func TestDeployWithoutTerminalPrintsTheChecksAndTheFix(t *testing.T) {
	env := newDeployEnv(t, "crm")
	writeFiles(t, env.appDir, map[string]string{"package.json": `{"dependencies":{"express":"4"}}`})

	err := env.cli.Deploy("", true)

	if err == nil {
		t.Fatal("no error")
	}
	for _, want := range []string{
		"launchd.toml",
		"package.json",
		`Launchd cannot find which database this app needs. Add launchd.toml with database = "sqlite", "postgresql", "json" or "none". Then run golaunchd deploy again.`,
		"--database",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error lacks %q:\n%v", want, err)
		}
	}
	if files := env.pushedFiles(t, "crm"); len(files) != 0 {
		t.Errorf("pushed %v", files)
	}
}

func TestDeployDatabaseFlagWritesTheFileAndSkipsTheQuestion(t *testing.T) {
	env := newDeployEnv(t, "crm")
	env.cli.Interactive = true
	writeFiles(t, env.appDir, map[string]string{"package.json": `{"dependencies":{"express":"4"}}`, "launchd.toml": "database = \"none\"\n"})

	if err := execute(env.cli, []string{"deploy", "--database", "json", "--no-browser"}); err != nil {
		t.Fatalf("%v\n%s", err, env.out)
	}

	written, _ := os.ReadFile(filepath.Join(env.appDir, "launchd.toml"))
	if string(written) != "database = \"json\"\n" {
		t.Errorf("launchd.toml is %q", written)
	}
	if strings.Contains(env.out.String(), "SQLite") {
		t.Errorf("the CLI asked:\n%s", env.out)
	}
}

func TestDeployDatabaseFlagRefusesAnUnknownValue(t *testing.T) {
	env := newDeployEnv(t, "crm")
	writeFiles(t, env.appDir, map[string]string{"app.rb": "puts 1"})

	err := execute(env.cli, []string{"deploy", "--database", "mysql", "--no-browser"})

	if err == nil || !strings.Contains(err.Error(), "mysql") {
		t.Fatalf("got %v", err)
	}
	if files := env.pushedFiles(t, "crm"); len(files) != 0 {
		t.Errorf("pushed %v", files)
	}
}
