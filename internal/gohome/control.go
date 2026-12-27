package gohome

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	protocol  = 1
	readyTime = 60 * time.Second
	maxStderr = 4096
)

// Options say what a control process runs.
type Options struct {
	CWD     string
	Session string // "" starts a new one
	Model   string
	Mode    string // ask, auto or yolo
}

type Skill struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Ready is the first line of a control process.
type Ready struct {
	Protocol      int     `json:"protocol"`
	SessionID     string  `json:"session_id"`
	Model         string  `json:"model"`
	ContextWindow int     `json:"context_window"`
	Mode          string  `json:"mode"`
	Parked        bool    `json:"parked"`
	Skills        []Skill `json:"skills"`
}

// Line is one line from gohome. Raw is the whole line; the fields are the ones
// GoMii itself needs.
type Line struct {
	Raw     json.RawMessage
	Type    string // of a protocol line
	Kind    string // of an agent event
	Session string
	ID      string // of a prompt
	Text    string // of a delta, a returned steer, a rewound message or a notice
	Outcome string
	Images  []Image
}

// Reply is gohome's answer to one line.
type Reply struct {
	OK    bool
	Code  string
	Error string
}

// Codes of a refused line. CodeGone is GoMii's own: gohome ended before it answered.
const (
	CodeRunning = "running"
	CodeIdle    = "idle"
	CodeWaiting = "waiting"
	CodeStale   = "stale"
	CodeBroad   = "broad_pattern"
	CodeInvalid = "invalid"
	CodeGone    = "gone"
)

// Control is a running `gohome --control`.
type Control struct {
	Ready Ready

	cmd    *exec.Cmd
	stdout *bufio.Reader
	stderr *tail

	writeMu sync.Mutex // guards stdin. Follow must never wait for it: a full pipe holds it
	stdin   io.WriteCloser

	mu      sync.Mutex
	ended   bool
	number  int
	waiting map[string]func(Reply)
}

// Start runs gohome and waits until it is ready. Call Follow next.
func (p Program) Start(o Options) (*Control, error) {
	args := []string{"--control", "--cwd=" + o.CWD}
	if o.Session != "" {
		args = append(args, "--session="+o.Session)
	}
	if o.Model != "" {
		args = append(args, "--model="+o.Model)
	}
	switch o.Mode {
	case "", "ask":
	case "auto", "yolo":
		args = append(args, "--"+o.Mode)
	default:
		return nil, fmt.Errorf("unknown mode %q", o.Mode)
	}
	c := &Control{cmd: p.command(context.Background(), args...), stderr: &tail{}, waiting: map[string]func(Reply){}}
	c.cmd.Stderr = c.stderr
	c.cmd.WaitDelay = 5 * time.Second // a program the agent left behind can hold the pipe
	stdout, err := c.cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if c.stdin, err = c.cmd.StdinPipe(); err != nil {
		return nil, err
	}
	if err := c.cmd.Start(); err != nil {
		return nil, fmt.Errorf("gohome does not start: %w", err)
	}
	c.stdout = bufio.NewReader(stdout)

	slow := time.AfterFunc(readyTime, func() { c.cmd.Process.Kill() })
	first, _ := c.stdout.ReadBytes('\n')
	slow.Stop()
	var head struct{ Type string }
	if json.Unmarshal(first, &head) != nil || head.Type != "ready" || json.Unmarshal(first, &c.Ready) != nil {
		c.cmd.Process.Kill()
		io.Copy(io.Discard, c.stdout)
		ended := c.cmd.Wait() // only then is all of stderr here
		return nil, failure(c.stderr.String(), errors.Join(errors.New("it did not get ready"), ended))
	}
	if c.Ready.Protocol != protocol {
		c.stdin.Close()
		io.Copy(io.Discard, c.stdout)
		c.cmd.Wait()
		return nil, fmt.Errorf("this gohome speaks protocol %d, GoMii needs protocol %d", c.Ready.Protocol, protocol)
	}
	return c, nil
}

// Follow reads gohome's lines until it exits. All calls come from one
// goroutine, in the order of the lines. onEnd gets what gohome wrote to stderr
// last.
func (c *Control) Follow(onLine func(Line), onEnd func(stderr string)) {
	go func() {
		for {
			raw, err := c.stdout.ReadBytes('\n')
			if err != nil {
				break
			}
			if line, ok := c.parse(raw[:len(raw)-1]); ok {
				onLine(line)
			}
		}
		c.cmd.Wait()
		c.mu.Lock()
		c.ended = true
		waiting := c.waiting
		c.waiting = nil
		c.mu.Unlock()
		for _, f := range waiting {
			f(Reply{Code: CodeGone, Error: "gohome ended before it answered."})
		}
		onEnd(c.stderr.String())
	}()
}

// parse reads one line. A reply goes to the one who waits for it.
func (c *Control) parse(raw []byte) (Line, bool) {
	var in struct {
		Type, Kind, Ref, Code, Error, ID, Outcome string
		OK                                        bool
		Content, TextDelta, ThinkingDelta         string
		RewoundText, Notice                       string
		Images                                    []Image
		EventSession                              string `json:"sessionID"`
		Session                                   string `json:"session_id"`
		Result                                    *struct{ Content string }
	}
	if json.Unmarshal(raw, &in) != nil {
		return Line{}, false
	}
	if in.Type == "reply" {
		c.mu.Lock()
		f := c.waiting[in.Ref]
		delete(c.waiting, in.Ref)
		c.mu.Unlock()
		if f != nil {
			f(Reply{in.OK, in.Code, in.Error})
		}
		return Line{}, false
	}
	if in.Result != nil && len(in.Result.Content) > maxResult {
		raw = shortenResult(raw)
	}
	return Line{
		Raw: raw, Type: in.Type, Kind: in.Kind, ID: in.ID, Outcome: in.Outcome, Images: in.Images,
		Session: in.EventSession + in.Session,
		Text:    in.Content + in.TextDelta + in.ThinkingDelta + in.RewoundText + in.Notice,
	}, true
}

// shortenResult shortens the text in a tool_result event.
func shortenResult(raw []byte) []byte {
	var event, result map[string]json.RawMessage
	var text string
	if json.Unmarshal(raw, &event) != nil || json.Unmarshal(event["result"], &result) != nil ||
		json.Unmarshal(result["content"], &text) != nil {
		return raw
	}
	result["content"], _ = json.Marshal(Shorten(text))
	event["result"], _ = json.Marshal(result)
	out, _ := json.Marshal(event)
	return out
}

// Delta returns the event that adds text to a reply or to its thinking.
func Delta(kind, session, text string) json.RawMessage {
	field := "textDelta"
	if kind == "thinking_delta" {
		field = "thinkingDelta"
	}
	out, _ := json.Marshal(map[string]string{"kind": kind, "sessionID": session, field: text})
	return out
}

// Send writes one line. onReply is called once, before gohome's next line is
// handed on, or when gohome is gone. It must not call Send.
func (c *Control) Send(kind string, fields map[string]any, onReply func(Reply)) {
	line := map[string]any{"type": kind}
	for k, v := range fields {
		line[k] = v
	}
	c.mu.Lock()
	if c.ended {
		c.mu.Unlock()
		onReply(Reply{Code: CodeGone, Error: "gohome is not running."})
		return
	}
	c.number++
	ref := strconv.Itoa(c.number)
	line["ref"] = ref
	c.waiting[ref] = onReply
	c.mu.Unlock()
	data, err := json.Marshal(line)
	if err != nil {
		panic(err) // callers give plain values only
	}
	// When this fails gohome is gone, and Follow answers.
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	c.stdin.Write(append(data, '\n'))
}

// Close lets go of gohome. An open prompt is parked, and a run that is at work
// goes on without GoMii.
func (c *Control) Close() {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	c.stdin.Close()
}

// tail keeps the end of what is written to it.
type tail struct {
	mu   sync.Mutex
	data []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.data = append(t.data, p...)
	if extra := len(t.data) - maxStderr; extra > 0 {
		t.data = append([]byte(nil), t.data[extra:]...)
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(strings.ToValidUTF8(string(t.data), ""))
}

// Kill ends gohome at once. The run is lost.
func (c *Control) Kill() error { return c.cmd.Process.Kill() }
