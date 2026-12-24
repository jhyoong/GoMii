// Package config reads ~/.gomii/config.json.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	Listen           string   `json:"listen"`
	Hosts            []string `json:"hosts"` // names the browser may use
	TLSCert          string   `json:"tlsCert"`
	TLSKey           string   `json:"tlsKey"`
	Gohome           string   `json:"gohome"`
	Projects         []string `json:"projects"`
	IdleCloseMinutes int      `json:"idleCloseMinutes"`
	AllowYolo        bool     `json:"allowYolo"`
}

// HTTPS reports whether GoMii serves HTTPS. Plain HTTP is for development.
func (c Config) HTTPS() bool { return c.TLSCert != "" }

// Load reads and checks the file. An unknown field is an error, so a typing
// mistake in a safety setting does not go unnoticed.
func Load(path string) (Config, error) {
	c := Config{Listen: "0.0.0.0:8443", Gohome: "gohome", IdleCloseMinutes: 10}
	f, err := os.Open(path)
	if err != nil {
		return c, err
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return c, fmt.Errorf("%s: %w", path, err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return c, fmt.Errorf("%s: there is text after the settings", path)
	}
	if err := c.check(); err != nil {
		return c, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

// CleanHost returns the name in a Host header: lower case, without port,
// brackets or final dot.
func CleanHost(host string) string {
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	return strings.TrimSuffix(strings.ToLower(host), ".")
}

func (c *Config) check() error {
	if len(c.Hosts) == 0 {
		return errors.New("hosts is empty: list the names or addresses you open GoMii with")
	}
	for i, h := range c.Hosts {
		if c.Hosts[i] = CleanHost(h); c.Hosts[i] == "" {
			return errors.New("hosts has an empty name")
		}
	}
	if (c.TLSCert == "") != (c.TLSKey == "") {
		return errors.New("tlsCert and tlsKey go together: set both or none")
	}
	if c.IdleCloseMinutes < 1 {
		return errors.New("idleCloseMinutes must be 1 or more")
	}
	for i, p := range c.Projects {
		if !filepath.IsAbs(p) {
			return fmt.Errorf("projects: %q is not an absolute path", p)
		}
		info, err := os.Stat(p)
		if err != nil {
			return fmt.Errorf("projects: %w", err)
		}
		if !info.IsDir() {
			return fmt.Errorf("projects: %s is not a folder", p)
		}
		c.Projects[i] = filepath.Clean(p)
	}
	return nil
}
