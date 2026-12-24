package runner

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/jhyoong/GoMii/test"
)

type recording struct {
	Name   string            `json:"name"`
	Before View              `json:"before"`
	Events []json.RawMessage `json:"events"`
	After  View              `json:"after"`
}

// TestRecord writes runs of the real gohome to the file $GOMII_RECORD. The web
// app's tests check with it that a snapshot and its events give the next
// snapshot. `make record` runs it.
func TestRecord(t *testing.T) {
	path := os.Getenv("GOMII_RECORD")
	if path == "" {
		t.Skip("only for `make record`")
	}
	f := setup(t)
	id := f.start("first")
	var all []recording
	before := f.view(id)
	next := func(name string) {
		t.Helper()
		f.process("idle")
		after := f.view(id)
		events, _, ok := f.log.Since(before.LastEvent)
		if !ok {
			t.Fatal("events are gone")
		}
		r := recording{Name: name, Before: before, After: after}
		for _, e := range events {
			if e.ID == after.LastEvent {
				r.Events = append(r.Events, e.Data)
				break
			}
			r.Events = append(r.Events, e.Data)
		}
		all = append(all, r)
		before = after
	}
	allow := func() { t.Helper(); f.must(f.Answer(f.process("waiting").Prompt.ID, Answer{Decision: "allow"})) }

	f.Model.Think(t, "What to say?", "Hello **you**.")
	next("thinking and text")

	f.send(id, "work", "sent")
	f.Model.Call(t, "I look at it.", "c1", "shell", map[string]string{"command": "echo one"})
	allow()
	f.Model.Shell(t, "c1", "exit 3") // the ID comes twice
	f.send(id, "a steer", "steered")
	f.must(f.Answer(f.process("waiting").Prompt.ID, Answer{Decision: "deny_steer", Content: "not this"}))
	f.Model.Say(t, "Fine.")
	next("tools, a steer and a denied call")

	how, err := f.Send(f.Project, id, "", Message{Text: "look", Images: []string{test.PNG(t, f.Home)}})
	if err != nil || how != "sent" {
		t.Fatal(how, err)
	}
	f.Model.Say(t, "A picture.")
	next("an image")

	f.send(id, "delegate", "sent")
	f.Model.Call(t, "", "s1", "subagent", map[string]string{"task": "look around"})
	allow()
	f.Model.Shell(t, "c3", "echo child")
	allow()
	f.Model.Say(t, "The child is done.")
	f.Model.Say(t, "All done.")
	next("a subagent")

	f.send(id, "wrong", "sent")
	f.Model.Begin(t, "some words")
	f.must(f.Stop(f.Project, id))
	next("a cancelled message")

	f.send(id, "go", "sent")
	f.Model.Shell(t, "c4", "echo x")
	f.must(f.Answer(f.process("waiting").Prompt.ID, Answer{Decision: "deny_stop"}))
	next("deny and stop")

	data, err := json.MarshalIndent(all, "", " ")
	f.must(err)
	text := strings.NewReplacer(f.Home, "/home/me", f.Project, "/home/me/project").Replace(string(data))
	f.must(os.WriteFile(path, []byte(text+"\n"), 0o644))
}
