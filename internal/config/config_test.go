package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func load(t *testing.T, text string) (Config, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return Load(path)
}

func TestLoadFillsDefaults(t *testing.T) {
	project := t.TempDir()
	c, err := load(t, fmt.Sprintf(`{"hosts":["GoMii.Home"],"projects":[%q]}`, project))
	if err != nil {
		t.Fatal(err)
	}
	if c.Listen != "0.0.0.0:8443" || c.Gohome != "gohome" || c.IdleCloseMinutes != 10 || c.AllowYolo {
		t.Errorf("defaults: %+v", c)
	}
	if c.Hosts[0] != "gomii.home" {
		t.Errorf("host is not lower case: %q", c.Hosts[0])
	}
	if c.HTTPS() {
		t.Error("HTTPS without a certificate")
	}
}

func TestLoadRefuses(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct{ text, want string }{
		"unknown field":    {`{"hosts":["a"],"allowYollo":true}`, "allowYollo"},
		"no hosts":         {`{}`, "hosts"},
		"empty host":       {`{"hosts":[""]}`, "hosts"},
		"cert without key": {`{"hosts":["a"],"tlsCert":"/c"}`, "tlsKey"},
		"relative project": {`{"hosts":["a"],"projects":["code"]}`, "absolute"},
		"missing project":  {`{"hosts":["a"],"projects":["/does/not/exist"]}`, "/does/not/exist"},
		"project is file":  {fmt.Sprintf(`{"hosts":["a"],"projects":[%q]}`, file), "not a folder"},
		"negative idle":    {`{"hosts":["a"],"idleCloseMinutes":-1}`, "idleCloseMinutes"},
		"trailing data":    {`{"hosts":["a"]} {}`, "after"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := load(t, tc.text)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("got %v, want an error with %q", err, tc.want)
			}
		})
	}
}

func TestCleanHost(t *testing.T) {
	for host, want := range map[string]string{
		"gomii.home": "gomii.home", "GoMii.home:8443": "gomii.home", "gomii.home.": "gomii.home",
		"[::1]:8443": "::1", "[::1]": "::1", "::1": "::1", "192.168.1.5:8443": "192.168.1.5",
		"": "", "gomii.home:8443:1": "gomii.home:8443:1",
	} {
		if got := CleanHost(host); got != want {
			t.Errorf("%q: got %q, want %q", host, got, want)
		}
	}
}
