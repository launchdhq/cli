package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const hostsCacheAge = 24 * time.Hour

type hosts struct {
	HubURL         string    `json:"hub_url"`
	AuthURL        string    `json:"auth_url"`
	GitURL         string    `json:"git_url"`
	GitEmailDomain string    `json:"git_email_domain"`
	FetchedAt      time.Time `json:"fetched_at"`
}

func (c *CLI) loadHosts() error {
	path := filepath.Join(c.ConfigDir, "hosts.json")
	var cached hosts
	data, cacheErr := os.ReadFile(path)
	if cacheErr == nil {
		cacheErr = json.Unmarshal(data, &cached)
	}
	current := cached
	if cacheErr != nil || time.Since(cached.FetchedAt) > hostsCacheAge {
		fetched, err := fetchHosts(c.Site)
		switch {
		case err == nil:
			current = fetched
			if err := os.MkdirAll(c.ConfigDir, 0o700); err != nil {
				return err
			}
			data, _ := json.Marshal(current)
			if err := os.WriteFile(path, data, 0o600); err != nil {
				return err
			}
		case cacheErr != nil:
			return fmt.Errorf("Cannot read the Launchd settings from %s: %w. Connect the computer to the internet, then try again.", c.Site, err)
		}
	}
	c.Public, c.API, c.Git, c.GitEmailDomain = current.HubURL, current.AuthURL, current.GitURL, current.GitEmailDomain
	return nil
}

func fetchHosts(site string) (hosts, error) {
	response, err := httpClient.Get(site + "/api/v1/cli/config")
	if err != nil {
		return hosts{}, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return hosts{}, fmt.Errorf("status %d", response.StatusCode)
	}
	var fetched hosts
	if err := json.NewDecoder(response.Body).Decode(&fetched); err != nil {
		return hosts{}, err
	}
	if fetched.HubURL == "" || fetched.AuthURL == "" || fetched.GitURL == "" || fetched.GitEmailDomain == "" {
		return hosts{}, errors.New("a value is missing")
	}
	fetched.FetchedAt = time.Now()
	return fetched, nil
}
