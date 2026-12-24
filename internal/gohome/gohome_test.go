package gohome

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// script is a program that stands in for gohome.
func script(t *testing.T, text string) Program {
	t.Helper()
	path := filepath.Join(t.TempDir(), "gohome")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+text), 0o700); err != nil {
		t.Fatal(err)
	}
	return Program{Path: path}
}

func TestLongResultsAreShortened(t *testing.T) {
	long := "start" + strings.Repeat("é", maxResult) + "end"
	raw, _ := json.Marshal(map[string]any{"kind": "tool_result", "sessionID": "s",
		"result": map[string]any{"toolUseID": "c1", "content": long, "isError": true}})
	line, ok := (&Control{}).parse(raw)
	var event struct {
		SessionID string
		Result    struct {
			ToolUseID, Content string
			IsError            bool
		}
	}
	if err := json.Unmarshal(line.Raw, &event); !ok || err != nil {
		t.Fatal(ok, err)
	}
	got := event.Result.Content
	if len(got) > maxResult+100 || !strings.HasPrefix(got, "start") || !strings.HasSuffix(got, "end") || !strings.Contains(got, "GoMii left out") {
		t.Errorf("%d bytes", len(got))
	}
	if event.SessionID != "s" || event.Result.ToolUseID != "c1" || !event.Result.IsError {
		t.Errorf("fields are lost: %+v", event.SessionID)
	}
	if got != Shorten(long) {
		t.Error("the event and the snapshot must show the same")
	}
	if Shorten("short") != "short" {
		t.Error("a short result was changed")
	}
}

func TestStartRefuses(t *testing.T) {
	for name, c := range map[string]struct{ script, want string }{
		"another protocol": {`echo '{"type":"ready","protocol":2}'; cat >/dev/null`, "protocol 2"},
		"an error":         {`echo "gohome: no model configured" >&2; exit 1`, "no model configured"},
		"other output":     {`echo hello; exit 0`, "did not get ready"},
	} {
		_, err := script(t, c.script).Start(Options{CWD: t.TempDir()})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := (Program{Path: "/no/gohome"}).Start(Options{}); err == nil {
		t.Error("a missing gohome starts")
	}
}

func TestSettingsStayInside(t *testing.T) {
	p := script(t, `echo '{"defaultModel":"a","modelConfig":{"a":{"apiKey":"secret","contextWindow":5}}} secret'`)
	if _, _, err := p.Models(t.Context(), "/"); err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("got %v", err)
	}
}
