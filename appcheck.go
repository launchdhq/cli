package main

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const maxCheckedFileBytes = 200_000

type appProblem struct {
	Found string `json:"found"`
	Why   string `json:"why"`
	Fix   string `json:"fix"`
}

// checkApp asks Launchd if the app in c.Dir can start. The check reads only the top folder and the public folder,
// so the CLI sends only those paths. A repo with 20,000 files stays under the 5,000 paths that Launchd takes.
func (c *CLI) checkApp() error {
	listed, err := c.git("ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return err
	}
	var paths []string
	public := false
	for _, file := range strings.Split(listed, "\x00") {
		switch {
		case file == "":
		case !strings.Contains(file, "/"):
			paths = append(paths, file)
		case strings.HasPrefix(file, "public/") && !public:
			public = true
			paths = append(paths, file)
		}
	}
	if len(paths) == 0 {
		return nil
	}

	files := map[string]string{}
	if content, err := os.ReadFile(filepath.Join(c.Dir, "package.json")); err == nil && len(content) <= maxCheckedFileBytes {
		files["package.json"] = string(content)
	}
	var answer struct {
		Problems []appProblem `json:"problems"`
	}
	if _, err := c.request(http.MethodPost, "/api/app-checks", "", map[string]any{"paths": paths, "files": files}, &answer); err != nil {
		return err
	}
	if len(answer.Problems) == 0 {
		return nil
	}
	messages := make([]string, len(answer.Problems))
	for i, problem := range answer.Problems {
		messages[i] = problem.Found + " " + problem.Why + " " + problem.Fix
	}
	return errors.New(strings.Join(messages, "\n"))
}
