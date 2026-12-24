// Package gohome runs the gohome program. It is the only Go package that knows
// its flags and its protocol (docs/CONTROL.md in the gohome repo).
package gohome

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"time"
)

const oneShotTime = 60 * time.Second

// Program is the gohome binary.
type Program struct{ Path string }

// Error is a gohome that failed. Its text is what gohome wrote to stderr.
type Error struct{ Text string }

func (e *Error) Error() string { return e.Text }

func failure(stderr string, err error) error {
	text := strings.TrimSpace(stderr)
	if text == "" {
		return fmt.Errorf("gohome: %w", err)
	}
	return &Error{strings.TrimPrefix(text, "gohome: ")}
}

// command prepares gohome in its own session, so a signal for GoMii's group
// does not reach it. The agent's shell inherits the environment, so nothing of
// GoMii goes into it.
func (p Program) command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, p.Path, args...)
	cmd.Env = slices.DeleteFunc(os.Environ(), func(v string) bool { return strings.HasPrefix(v, "GOMII_") })
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd
}

func (p Program) run(ctx context.Context, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, oneShotTime)
	defer cancel()
	cmd := p.command(ctx, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, failure(stderr.String(), err)
	}
	return stdout.Bytes(), nil
}

// Listing is one saved session.
type Listing struct {
	ID         string    `json:"id"`
	CWD        string    `json:"cwd"`
	Title      string    `json:"title"`
	StartedAt  time.Time `json:"startedAt"`
	LastActive time.Time `json:"lastActive"`
	Parked     bool      `json:"parked"`
	Live       bool      `json:"live"`
	LockMode   string    `json:"lockMode,omitempty"`
}

// List returns the sessions of all folders, newest activity first.
func (p Program) List(ctx context.Context) ([]Listing, error) {
	out, err := p.run(ctx, "--list-sessions")
	if err != nil {
		return nil, err
	}
	var list []Listing
	for dec := json.NewDecoder(bytes.NewReader(out)); dec.More(); {
		var l Listing
		if err := dec.Decode(&l); err != nil {
			return nil, fmt.Errorf("gohome --list-sessions: %w", err)
		}
		list = append(list, l)
	}
	return list, nil
}

// Session is a saved session as it is on disk.
type Session struct {
	ID        string          `json:"id"`
	CWD       string          `json:"cwd"`
	Model     string          `json:"model"`
	State     string          `json:"state"` // running, parked, finished, lost or open
	Usage     json.RawMessage `json:"usage"`
	Messages  []Message       `json:"messages"`
	Subagents []Subagent      `json:"subagents"`
}

type Subagent struct {
	ID               string    `json:"id"`
	ParentToolUseIDs []string  `json:"parentToolUseIDs"`
	Messages         []Message `json:"messages"`
}

type Message struct {
	Role       string  `json:"role"`
	Content    []Block `json:"content"`
	StopReason string  `json:"stopReason,omitempty"`
}

type Block struct {
	Kind         string  `json:"kind"`
	Text         string  `json:"text,omitempty"`
	ToolUseID    string  `json:"toolUseId,omitempty"`
	ToolName     string  `json:"toolName,omitempty"`
	InputJSON    string  `json:"inputJson,omitempty"`
	InvalidInput bool    `json:"invalidInput,omitempty"`
	ResultText   string  `json:"resultText,omitempty"`
	IsError      bool    `json:"isError,omitempty"`
	Images       []Image `json:"images,omitempty"`
}

type Image struct {
	Path      string `json:"path"`
	MediaType string `json:"mediaType"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Source    string `json:"source,omitempty"`
}

// Show reads a saved session. It starts no run and takes no lock.
func (p Program) Show(ctx context.Context, cwd, id string) (Session, error) {
	var s Session
	out, err := p.run(ctx, "--cwd="+cwd, "--show-session="+id)
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(out, &s); err != nil {
		return s, fmt.Errorf("gohome --show-session: %w", err)
	}
	shorten(s.Messages)
	for _, a := range s.Subagents {
		shorten(a.Messages)
	}
	return s, nil
}

func shorten(messages []Message) {
	for _, m := range messages {
		for i := range m.Content {
			m.Content[i].ResultText = Shorten(m.Content[i].ResultText)
		}
	}
}

// maxResult is how much of a tool result goes to a browser. A phone cannot
// show megabytes, and the model still gets everything.
const maxResult = 30_000

// Shorten cuts the middle out of a long tool result.
func Shorten(text string) string {
	if len(text) <= maxResult {
		return text
	}
	head := strings.ToValidUTF8(text[:maxResult*2/3], "")
	tail := strings.ToValidUTF8(text[len(text)-maxResult/3:], "")
	return fmt.Sprintf("%s\n\n[GoMii left out %d bytes here]\n\n%s", head, len(text)-len(head)-len(tail), tail)
}

// Stop asks a run in the background to stop.
func (p Program) Stop(ctx context.Context, cwd, id string) error {
	_, err := p.run(ctx, "--cwd="+cwd, "--stop-session="+id)
	return err
}

func (p Program) Delete(ctx context.Context, cwd, id string) error {
	_, err := p.run(ctx, "--cwd="+cwd, "--delete-session="+id)
	return err
}

type Model struct {
	Name          string `json:"name"`
	ContextWindow int    `json:"contextWindow"`
}

// Models returns the models a folder can use and the name of the default one.
// Nothing else of the settings leaves this function: they can hold secrets.
func (p Program) Models(ctx context.Context, cwd string) (models []Model, standard string, err error) {
	out, err := p.run(ctx, "--cwd="+cwd, "--config")
	if err != nil {
		return nil, "", err
	}
	var settings struct {
		DefaultModel string
		ModelConfig  map[string]struct{ ContextWindow int }
	}
	if json.Unmarshal(out, &settings) != nil {
		return nil, "", errors.New("gohome --config: the output is not valid") // the error could quote a secret
	}
	models = []Model{}
	for name, m := range settings.ModelConfig {
		models = append(models, Model{name, m.ContextWindow})
	}
	slices.SortFunc(models, func(a, b Model) int { return strings.Compare(a.Name, b.Name) })
	return models, settings.DefaultModel, nil
}
