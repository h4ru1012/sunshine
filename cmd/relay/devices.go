package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"

	"github.com/h4ru1012/sunshine/internal/wol"
)

// deviceConfig is one entry of devices.json, a list written by deploy/pi/add-device.sh:
//
//	[{"id":"nas","name":"NAS","type":"nas","mac":"00-00-00-00-00-00",
//	  "agent_url":"http://192.0.2.20:8766","agent_token":"..."}]
type deviceConfig struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Type       string   `json:"type"` // "pc" (default) or "nas"
	MAC        string   `json:"mac"`  // more than one with commas, for a machine whose OS shows another MAC than its LAN card
	AgentURL   string   `json:"agent_url"`
	AgentToken string   `json:"agent_token"`
	Broadcasts []string `json:"broadcast"` // default: those of the first PC
}

func (c deviceConfig) macs() []string {
	var out []string
	for _, m := range strings.Split(c.MAC, ",") {
		if m = strings.TrimSpace(m); m != "" {
			out = append(out, m)
		}
	}
	return out
}

const defaultDevices = "/etc/sunshine/devices.json"

// readDevices reads the extra devices. Not having the file is fine unless it was named.
func readDevices(path string) ([]deviceConfig, error) {
	named := path != ""
	if !named {
		path = defaultDevices
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) && !named {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []deviceConfig
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return out, nil
}

var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// checkDevices fills in defaults and refuses anything that could not work.
func checkDevices(in []deviceConfig, broadcasts []string) ([]deviceConfig, error) {
	seen := map[string]bool{}
	out := make([]deviceConfig, 0, len(in))
	for i, c := range in {
		bad := func(format string, a ...any) error {
			return fmt.Errorf("device %q: "+format, append([]any{c.ID}, a...)...)
		}
		if !idPattern.MatchString(c.ID) {
			return nil, bad("id must be lower-case letters, digits and -")
		}
		if seen[c.ID] {
			return nil, bad("id used twice")
		}
		seen[c.ID] = true
		if c.Name == "" && i > 0 {
			c.Name = c.ID
		}
		if c.Type == "" {
			c.Type = "pc"
		}
		if _, ok := gracesOf[c.Type]; !ok {
			return nil, bad("type must be pc or nas")
		}
		if len(c.macs()) == 0 {
			return nil, bad("no mac")
		}
		for _, m := range c.macs() {
			if _, err := wol.MagicPacket(m); err != nil {
				return nil, bad("%v", err)
			}
		}
		c.AgentURL = strings.TrimRight(c.AgentURL, "/")
		if u, err := url.Parse(c.AgentURL); err != nil || u.Scheme != "http" || u.Host == "" {
			return nil, bad("agent_url must look like http://address:8766")
		}
		if len(c.AgentToken) < 32 {
			return nil, bad("agent_token must be at least 32 characters")
		}
		if len(c.Broadcasts) == 0 {
			c.Broadcasts = broadcasts
		}
		out = append(out, c)
	}
	return out, nil
}
