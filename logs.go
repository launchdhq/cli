package main

import (
	"cmp"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

type appLogs struct {
	DeployStatus string   `json:"deploy_status"`
	DeployLog    []string `json:"deploy_log"`
	AppLog       []string `json:"app_log"`
}

func (c *CLI) Logs(name string) (appLogs, error) {
	cfg, err := c.loadConfig()
	if err != nil {
		return appLogs{}, errLoggedOut
	}
	var logs appLogs
	_, err = c.request(http.MethodGet, appPath(cmp.Or(c.Org, cfg.Username), name, "/logs"), cfg.Token, nil, &logs)
	if errors.Is(err, errNotFound) {
		return logs, fmt.Errorf("You have no app with the name %s.", name)
	}
	return logs, err
}

func (l appLogs) String() string {
	return fmt.Sprintf("Deploy log (%s):\n%s\nApp log:\n%s", l.DeployStatus, lines(l.DeployLog), lines(l.AppLog))
}

func lines(log []string) string {
	if len(log) == 0 {
		return "(empty)\n"
	}
	return strings.Join(log, "\n") + "\n"
}
