package main

import (
	"errors"
	"fmt"
	"strings"
)

func hostingProfile(c *Config, s *Site) *ServerProfile {
	return findServer(c, firstNonEmpty(s.Server, c.ActiveServer))
}

func activeDirectEngine(c *Config) bool {
	p := findServer(c, c.ActiveServer)
	return p != nil && p.Engine == "lite"
}

func resolvedHostingIDs(c *Config, s *Site) []string {
	copy := *s
	copy.Server = firstNonEmpty(s.Server, c.ActiveServer)
	return siteServerIDs(&copy)
}

// Target-specific deployment handles its own reconnect and local hosting.
func deploymentNeedsActiveSSH(c *Config, s *Site, draft bool) bool {
	return !draft && !useTargetDeployment(c, s)
}

func checkDeploymentConnection(s *Site, draft bool) error {
	c := snapshotConfig()
	if deploymentNeedsActiveSSH(&c, s, draft) && !sshS.connected() {
		return reconnectSavedSSH(c)
	}
	return nil
}

func restartHostedSite(s *Site) error {
	c := snapshotConfig()
	p := hostingProfile(&c, s)
	if p != nil && p.Kind == "thispc" {
		return errors.New("this project uses the local web server; restart Rover to restart that server")
	}
	if p != nil && p.Engine == "lite" {
		r, err := runnerFor(&c, p)
		if err != nil {
			return err
		}
		out, err := runOut(r, "nginx -t && (nginx -s reload || systemctl reload nginx)")
		if err != nil {
			return fmt.Errorf("Nginx reload failed: %w: %s", err, strings.TrimSpace(out))
		}
		return nil
	}
	api, err := newCoolify()
	if err != nil {
		return err
	}
	return api.Deploy(s.AppUUID)
}
