package main

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	maxCheckedFileBytes = 200_000
	noProblems          = "Launchd found no problems."
)

type appProblem struct {
	Found string `json:"found"`
	Why   string `json:"why"`
	Fix   string `json:"fix"`
}

// Check is the check command. It reads the app in c.Dir and makes no Git repo.
func (c *CLI) Check() error {
	if paths, err := c.appPaths(); err == nil && len(paths) == 0 {
		return errors.New("This folder has no files. Run golaunchd check in the folder of the app.")
	}
	if err := c.checkApp(); err != nil {
		return err
	}
	fmt.Fprintln(c.Out, noProblems)
	return nil
}

func (c *CLI) checkApp() error {
	paths, err := c.appPaths()
	if err != nil || len(paths) == 0 {
		return err
	}
	files := map[string]string{}
	if content, err := os.ReadFile(filepath.Join(c.Dir, "package.json")); err == nil && len(content) <= maxCheckedFileBytes {
		files["package.json"] = string(content)
	}
	problems, err := c.appProblems(paths, files)
	if err != nil || problems == "" {
		return err
	}
	return errors.New(problems)
}

// appPaths gives the paths that the check reads: the top folder and one file of the public folder.
// A repo with 20,000 files stays under the 5,000 paths that Launchd takes.
func (c *CLI) appPaths() ([]string, error) {
	var listed []string
	if _, err := os.Stat(filepath.Join(c.Dir, ".git")); err == nil {
		out, err := c.git("ls-files", "-z", "--cached", "--others", "--exclude-standard")
		if err != nil {
			return nil, err
		}
		listed = strings.Split(out, "\x00")
	} else {
		for _, folder := range []string{"", "public"} {
			entries, _ := os.ReadDir(filepath.Join(c.Dir, folder))
			for _, entry := range entries {
				if !entry.IsDir() || folder == "public" {
					listed = append(listed, path.Join(folder, entry.Name()))
				}
			}
		}
	}

	var paths []string
	public := false
	for _, file := range listed {
		switch {
		case file == "":
		case !strings.Contains(file, "/"):
			paths = append(paths, file)
		case strings.HasPrefix(file, "public/") && !public:
			public = true
			paths = append(paths, file)
		}
	}
	return paths, nil
}

// appProblems asks Launchd to check the app. It gives one line for each problem, or "" for no problem.
func (c *CLI) appProblems(paths []string, files map[string]string) (string, error) {
	var answer struct {
		Problems []appProblem `json:"problems"`
	}
	status, err := c.request(http.MethodPost, "/api/v1/app-checks", "", map[string]any{"paths": paths, "files": files}, &answer)
	if status == http.StatusUnprocessableEntity {
		return "", errors.New("Launchd refused the check. Send 1 to 5,000 paths, and at most 1 MB of files.")
	}
	if err != nil {
		return "", err
	}
	messages := make([]string, len(answer.Problems))
	for i, problem := range answer.Problems {
		messages[i] = problem.Found + " " + problem.Why + " " + problem.Fix
	}
	return strings.Join(messages, "\n"), nil
}
