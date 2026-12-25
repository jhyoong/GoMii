package runner

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jhyoong/GoMii/internal/gohome"
	"github.com/jhyoong/GoMii/test"
)

type fixture struct {
	*test.World
	*Manager
	t *testing.T
}

func setup(t *testing.T) *fixture {
	w := test.New(t)
	m := NewManager(w.Gohome, NewLog(32<<20), time.Hour)
	f := &fixture{w, m, t}
	t.Cleanup(func() {
		if t.Failed() {
			events, _, _ := m.log.Since(m.log.id(0))
			for _, e := range events {
				t.Logf("%s %.300s", e.ID, e.Data)
			}
		}
		m.mu.Lock()
		a := m.active
		m.mu.Unlock()
		if a != nil {
			a.Send("cancel", nil, func(gohome.Reply) {})
			a.Close()
			<-a.done
		}
	})
	return f
}

// wait waits until the state fits.
func (f *fixture) wait(what string, fits func(State) bool) State {
	f.t.Helper()
	end := time.Now().Add(test.Wait)
	for {
		s, id := f.State()
		if fits(s) {
			return s
		}
		_, more, _ := f.log.Since(id)
		select {
		case <-more:
		case <-time.After(time.Until(end)):
			f.t.Fatalf("timeout: %s. State: %+v", what, s)
		}
	}
}

func (f *fixture) process(p string) State {
	f.t.Helper()
	return f.wait(p, func(s State) bool { return s.Process == p })
}

func (f *fixture) start(text string) string {
	f.t.Helper()
	id, err := f.New(f.Project, "main", "ask", Message{Text: text})
	if err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f *fixture) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) send(id, text, want string) {
	f.t.Helper()
	if how, err := f.Send(f.Project, id, "", Message{Text: text}); err != nil || how != want {
		f.t.Fatalf("send %q: %q %v, want %q", text, how, err, want)
	}
}

func (f *fixture) refused(err error, code string) {
	f.t.Helper()
	var r *Refused
	if !errors.As(err, &r) || r.Code != code {
		f.t.Fatalf("got %v, want refusal %q", err, code)
	}
}

func (f *fixture) view(id string) View {
	f.t.Helper()
	v, err := f.View(f.t.Context(), f.Project, id)
	f.must(err)
	return v
}

// texts are the texts and tool results of a session, as one line.
func texts(messages []gohome.Message) string {
	var out []string
	for _, m := range messages {
		for _, b := range m.Content {
			switch b.Kind {
			case "text":
				out = append(out, m.Role+":"+b.Text)
			case "tool_use":
				out = append(out, "call:"+b.ToolName)
			}
		}
	}
	return strings.Join(out, "|")
}

// kinds lists the events after id, without deltas and states.
func (f *fixture) kinds(id string) string {
	events, _, ok := f.log.Since(id)
	if !ok {
		f.t.Fatal("events are gone")
	}
	var out []string
	for _, e := range events {
		var v struct{ Kind, Type string }
		json.Unmarshal(e.Data, &v)
		if k := v.Kind + v.Type; k != "token_delta" && k != "state" && k != "usage_updated" {
			out = append(out, k)
		}
	}
	return strings.Join(out, " ")
}

func TestConversation(t *testing.T) {
	f := setup(t)
	id := f.start("hello")
	before := f.view(id)
	if len(before.Messages) != 0 || before.Model != "main" || before.App.Mode != "ask" {
		t.Errorf("first view: %+v", before)
	}
	f.Model.Say(t, "hi there")
	f.process("idle")
	want := "user_message sending turn_done run_done run_end"
	if got := f.kinds(before.LastEvent); got != want {
		t.Errorf("events: %s, want %s", got, want)
	}
	after := f.view(id)
	if got := texts(after.Messages); got != "user:hello|assistant:hi there" {
		t.Error(got)
	}
	// The run is in the snapshot now, so it is not in the events after it.
	if got := f.kinds(after.LastEvent); got != "" {
		t.Errorf("events after the snapshot: %s", got)
	}
	f.send(id, "again", "sent")
	f.Model.Say(t, "yes")
	f.process("idle")
	if got := texts(f.view(id).Messages); !strings.HasSuffix(got, "|user:again|assistant:yes") {
		t.Error(got)
	}
}

func TestApproval(t *testing.T) {
	f := setup(t)
	id := f.start("go")
	f.Model.Shell(t, "c1", "touch marker")
	s := f.process("waiting")
	if s.Prompt == nil || s.Prompt.Session != id || !strings.Contains(string(s.Prompt.Request), "touch marker") {
		t.Fatalf("prompt: %+v", s.Prompt)
	}
	f.refused(f.Answer("other", Answer{Decision: "allow"}), CodeAnswered)
	f.refused(f.Answer(s.Prompt.ID, Answer{Decision: "nonsense"}), gohome.CodeInvalid)
	f.must(f.Answer(s.Prompt.ID, Answer{Decision: "allow"}))
	f.refused(f.Answer(s.Prompt.ID, Answer{Decision: "allow"}), CodeAnswered)

	// The model server repeats the ID of the call. The old answer must not fit.
	f.Model.Shell(t, "c1", "touch marker2")
	next := f.process("waiting")
	f.refused(f.Answer(s.Prompt.ID, Answer{Decision: "allow"}), CodeAnswered)
	f.must(f.Answer(next.Prompt.ID, Answer{Decision: "deny_steer", Content: "not that"}))
	f.Model.Say(t, "ok")
	f.process("idle")
	if _, err := os.Stat(filepath.Join(f.Project, "marker")); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(f.Project, "marker2")); err == nil {
		t.Error("the denied call ran")
	}
	if r := f.Model.Requests(); !strings.Contains(r[len(r)-1], "not that") {
		t.Error("the model did not get the message")
	}
}

func TestAlwaysAllow(t *testing.T) {
	f := setup(t)
	f.start("go")
	f.Model.Shell(t, "c1", "node build.js")
	s := f.process("waiting")
	f.refused(f.Answer(s.Prompt.ID, Answer{Decision: "allow_always", Pattern: `^node build\.js`}), CodeBroad)
	f.must(f.Answer(s.Prompt.ID, Answer{Decision: "allow_always", Pattern: `^node build\.js`, AllowBroad: true}))
	f.Model.Shell(t, "c2", "node build.js")
	f.Model.Say(t, "done") // no second approval
	f.process("idle")
}

func TestQuestion(t *testing.T) {
	f := setup(t)
	f.start("go")
	f.Model.Call(t, "", "q1", "question", map[string]any{"questions": []any{map[string]any{
		"label": "DB", "question": "Which?", "options": []any{
			map[string]string{"label": "sqlite", "description": "a file"},
			map[string]string{"label": "postgres", "description": "a server"}}}}})
	s := f.process("waiting")
	f.refused(f.Answer(s.Prompt.ID, Answer{Answers: json.RawMessage(`[{"selected":["mysql"],"text":""}]`)}), gohome.CodeInvalid)
	f.must(f.Answer(s.Prompt.ID, Answer{Answers: json.RawMessage(`[{"selected":["sqlite"],"text":""}]`)}))
	f.Model.Say(t, "fine")
	f.process("idle")
	if r := f.Model.Requests(); !strings.Contains(r[len(r)-1], "sqlite") {
		t.Error("no answer")
	}
}

func TestSteerAndQueue(t *testing.T) {
	f := setup(t)
	id := f.start("go")
	f.Model.Shell(t, "c1", "echo one")
	s := f.process("waiting")
	f.send(id, "steer me", "steered")
	f.send(id, "second", "queued")
	f.send(id, "third", "queued")
	f.send(id, "gone", "queued")
	now, _ := f.State()
	if now.Steers[id] != "steer me" || len(now.Queue[id]) != 3 {
		t.Fatalf("state: %+v", now)
	}
	q := now.Queue[id]
	q[1].Text = "third, edited"
	f.EditQueue(id, append([]Message{{ID: "99", Text: "was sent already"}}, q[:2]...))
	f.must(f.Answer(s.Prompt.ID, Answer{Decision: "allow"}))
	f.Model.Say(t, "steered")
	f.Model.Say(t, "queue read")
	end := f.wait("end", func(s State) bool { return s.Process == "idle" && len(s.Queue[id]) == 0 })
	if len(end.Steers) != 0 {
		t.Errorf("steers: %v", end.Steers)
	}
	want := "user:go|call:shell|user:steer me|assistant:steered|user:second\nthird, edited|assistant:queue read"
	if got := texts(f.view(id).Messages); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestStopGivesTheMessageBack(t *testing.T) {
	f := setup(t)
	id := f.start("first")
	f.Model.Say(t, "ok")
	f.process("idle")
	f.send(id, "wrong", "sent")
	f.Model.Begin(t, "some words")
	f.send(id, "steer", "steered")
	f.send(id, "queued", "queued")
	f.must(f.Stop(f.Project, id))
	s := f.process("idle")
	if got := s.Returned[id]; !strings.Contains(got, "wrong") || !strings.Contains(got, "steer") {
		t.Errorf("returned: %q", got)
	}
	if len(s.Queue[id]) != 1 {
		t.Errorf("the queue must wait after a stop: %+v", s.Queue)
	}
	if got := texts(f.view(id).Messages); got != "user:first|assistant:ok" {
		t.Error(got)
	}
	if f.TakeReturned(id) == "" || f.TakeReturned(id) != "" {
		t.Error("the text must go to one browser")
	}
	f.send(id, "", "sent") // sends the queue
	f.Model.Say(t, "fine")
	f.process("idle")
}

func TestParkAndGoOn(t *testing.T) {
	f := setup(t)
	id := f.start("go")
	f.refused(f.Park(id), CodeRunning)
	f.Model.Shell(t, "c1", "touch marker")
	f.process("waiting")
	f.must(f.Park(id))
	f.process("none")
	if v := f.view(id); v.State != "parked" {
		t.Errorf("state %s", v.State)
	}
	f.must(f.Open(f.Project, id))
	s := f.process("waiting")
	f.send(id, "while it waits", "steered")
	f.must(f.Answer(s.Prompt.ID, Answer{Decision: "allow"}))
	f.Model.Say(t, "done")
	f.process("idle")
	want := "user:go|call:shell|user:while it waits|assistant:done"
	if got := texts(f.view(id).Messages); got != want {
		t.Error(got)
	}
}

func TestMessageToAParkedSession(t *testing.T) {
	f := setup(t)
	id := f.start("go")
	f.Model.Shell(t, "c1", "touch marker")
	f.process("waiting")
	f.must(f.Park(id))
	f.send(id, "and this", "steered")
	s := f.process("waiting")
	f.must(f.Answer(s.Prompt.ID, Answer{Decision: "deny_stop"}))
	// The session reads no more messages, so it goes back to the input box.
	if s := f.process("idle"); len(s.Steers) != 0 || s.Returned[id] != "and this" {
		t.Errorf("steers: %v, returned: %v", s.Steers, s.Returned)
	}
	if got := texts(f.view(id).Messages); got != "user:go|call:shell" {
		t.Error(got)
	}
}

func TestOneRunAtATime(t *testing.T) {
	f := setup(t)
	first := f.start("one")
	f.Model.Say(t, "ok")
	f.process("idle")
	second := f.start("two") // an idle process makes room
	_, err := f.Send(f.Project, first, "", Message{Text: "x"})
	f.refused(err, CodeBusy)
	f.Model.Shell(t, "c1", "echo x")
	f.process("waiting")
	_, err = f.Send(f.Project, first, "", Message{Text: "x"})
	f.refused(err, CodeBusyAsks)
	f.refused(f.Delete(f.Project, second), CodeRunning)
	f.must(f.Park(second))
	f.send(first, "x", "sent")
	f.Model.Say(t, "y")
	f.process("idle")
}

func TestIdleClose(t *testing.T) {
	f := setup(t)
	f.idle = 50 * time.Millisecond
	id := f.start("one")
	time.Sleep(150 * time.Millisecond) // a run is not idle
	if s, _ := f.State(); s.Process != "running" {
		t.Fatal(s.Process)
	}
	f.Model.Say(t, "ok")
	f.process("none")
	f.idle = time.Hour
	f.send(id, "two", "sent")
	f.Model.Say(t, "ok")
	f.process("idle")
}

func TestModelAndMode(t *testing.T) {
	f := setup(t)
	id := f.start("one")
	f.refused(f.SetModel(id, "other"), CodeRunning)
	f.must(f.SetMode(id, "yolo"))
	f.Model.Shell(t, "c1", "echo x")
	f.Model.Say(t, "ok") // no approval
	f.process("idle")

	f.must(f.SetModel(id, "other"))
	if v := f.view(id); v.Model != "other" || v.App.Process != "none" {
		t.Errorf("%s %s", v.Model, v.App.Process)
	}
	f.send(id, "two", "sent")
	if s, _ := f.State(); s.Model != "other" || s.Mode != "ask" {
		t.Errorf("model %s, mode %s", s.Model, s.Mode)
	}
	f.Model.Say(t, "ok")
	f.process("idle")
	if r := f.Model.Requests(); !strings.Contains(r[len(r)-1], `"model":"other"`) {
		t.Error("asked another model")
	}

	f.Settings(t, "main")
	f.must(f.SetModel(id, "main"))
	f.must(f.SetMode(id, "auto"))
	if v := f.view(id); v.NextMode != "auto" {
		t.Errorf("next mode %q", v.NextMode)
	}
}

func TestModelIsGone(t *testing.T) {
	f := setup(t)
	id, err := f.New(f.Project, "other", "ask", Message{Text: "one"})
	f.must(err)
	f.Model.Say(t, "ok")
	f.process("idle")
	f.close(f.of(id))
	f.Settings(t, "main")
	_, err = f.Send(f.Project, id, "", Message{Text: "two"})
	f.refused(err, CodeModelGone)
	f.must(f.SetModel(id, "main"))
	f.send(id, "two", "sent")
	f.Model.Say(t, "ok")
	f.process("idle")
	f.close(f.of(id))
	// gohome has written the new model down, so GoMii need not remember it.
	if len(f.nextModel) != 0 || f.view(id).Model != "main" {
		t.Errorf("next %v, view %s", f.nextModel, f.view(id).Model)
	}
}

func TestSubagent(t *testing.T) {
	f := setup(t)
	id := f.start("go")
	begin := f.view(id).LastEvent
	f.Model.Call(t, "", "s1", "subagent", map[string]string{"task": "look around"})
	f.must(f.Answer(f.process("waiting").Prompt.ID, Answer{Decision: "allow"}))
	f.Model.Shell(t, "c1", "echo child")
	s := f.process("waiting")
	child := s.Prompt.Session
	if child == id || child == "" {
		t.Fatalf("prompt of %q", child)
	}
	if how, err := f.Send(f.Project, id, child, Message{Text: "hurry"}); err != nil || how != "steered" {
		t.Fatal(how, err)
	}
	_, err := f.Send(f.Project, id, child, Message{Text: "more"})
	f.refused(err, gohome.CodeWaiting)
	f.must(f.Answer(s.Prompt.ID, Answer{Decision: "allow"}))
	f.Model.Say(t, "child done")
	f.Model.Say(t, "all done")
	f.process("idle")
	_, err = f.Send(f.Project, id, child, Message{Text: "late"})
	f.refused(err, gohome.CodeIdle)
	if got := f.kinds(begin); !strings.Contains(got, "session_started") || !strings.Contains(got, "session_ended") {
		t.Error(got)
	}
	v := f.view(id)
	if len(v.Subagents) != 1 || v.Subagents[0].ID != child || !strings.Contains(texts(v.Subagents[0].Messages), "hurry") {
		t.Errorf("%+v", v.Subagents)
	}
}

func TestCompact(t *testing.T) {
	f := setup(t)
	id := f.start("one")
	f.Model.Say(t, strings.Repeat("long reply ", 200))
	f.process("idle")
	for range 3 {
		f.send(id, "more", "sent")
		f.Model.Say(t, strings.Repeat("long reply ", 200))
		f.process("idle")
	}
	before := f.view(id)
	f.must(f.Compact(f.Project, id))
	f.Model.Say(t, "the summary")
	f.process("idle")
	if got := f.kinds(before.LastEvent); !strings.Contains(got, "compacted") {
		t.Error(got)
	}
	after := f.view(id)
	if len(after.Messages) >= len(before.Messages) || !strings.Contains(texts(after.Messages), "the summary") {
		t.Errorf("%d messages before, %d after", len(before.Messages), len(after.Messages))
	}
}

func TestFailedRun(t *testing.T) {
	f := setup(t)
	id := f.start("one")
	begin := f.view(id).LastEvent
	f.Model.Fail(t)
	f.process("idle")
	events, _, _ := f.log.Since(begin)
	found := false
	for _, e := range events {
		found = found || strings.Contains(string(e.Data), `"outcome":"error"`)
	}
	if !found && !strings.Contains(texts(f.view(id).Messages), "Run failed") {
		t.Error("the browser does not learn about the error")
	}
	f.send(id, "again", "sent")
	f.Model.Say(t, "ok")
	f.process("idle")
}

func TestGohomeDies(t *testing.T) {
	f := setup(t)
	id := f.start("one")
	f.Model.Begin(t, "some")
	f.send(id, "steer", "steered")
	f.must(f.of(id).Kill())
	s := f.process("none")
	if !strings.Contains(s.Error, "ended during the run") || s.Returned[id] != "steer" {
		t.Errorf("%+v", s)
	}
	f.send(id, "two", "sent")
	if s, _ := f.State(); s.Error != "" {
		t.Errorf("the old error stays: %s", s.Error)
	}
	f.Model.Say(t, "ok")
	f.process("idle")
}

func TestDelete(t *testing.T) {
	f := setup(t)
	id := f.start("one")
	f.Model.Say(t, "ok")
	f.process("idle")
	f.must(f.Delete(f.Project, id))
	if _, err := f.View(t.Context(), f.Project, id); err == nil {
		t.Error("the session is still there")
	}
}

func TestStartErrorsAreShown(t *testing.T) {
	f := setup(t)
	id := f.start("one")
	f.Model.Say(t, "ok")
	f.process("idle")
	other := NewManager(f.Gohome, NewLog(1<<20), time.Hour)
	_, err := other.Send(f.Project, id, "", Message{Text: "x"})
	if err == nil || !strings.Contains(err.Error(), id) {
		t.Errorf("got %v", err)
	}
	if s, _ := other.State(); s.Process != "none" {
		t.Error(s.Process)
	}
	if _, err := f.New(f.Project, "main", "ask", Message{Images: []string{"/nothing.png"}}); err == nil {
		t.Error("a missing image was accepted")
	}
	f.process("none")
}

func TestEnvironmentAndSecrets(t *testing.T) {
	t.Setenv("GOMII_SOMETHING", "x")
	f := setup(t)
	id := f.start("go")
	begin := f.view(id).LastEvent
	f.Model.Shell(t, "c1", "env | grep GOMII_ | wc -l | tr -d ' ' | sed 's/^/count=/'")
	s := f.process("waiting")
	f.must(f.Answer(s.Prompt.ID, Answer{Decision: "allow", SudoPassword: "top-secret"}))
	f.Model.Say(t, "ok")
	f.process("idle")
	events, _, _ := f.log.Since(begin)
	all := ""
	for _, e := range events {
		all += string(e.Data)
	}
	if !strings.Contains(all, "count=0") {
		t.Error("the agent's shell sees GOMII_ variables")
	}
	if strings.Contains(all, "top-secret") {
		t.Error("the password is in an event")
	}
}

func TestImages(t *testing.T) {
	f := setup(t)
	path := test.PNG(t, f.Home)
	id, err := f.New(f.Project, "main", "ask", Message{Text: "look", Images: []string{path}})
	f.must(err)
	begin := f.view(id).LastEvent
	if _, err := os.Stat(path); err == nil {
		t.Error("the upload was not deleted")
	}
	f.Model.Say(t, "nice")
	f.process("idle")
	if got := f.kinds(begin); !strings.Contains(got, "user_message") || !strings.Contains(got, "user_images") {
		t.Error(got)
	}
	found := false
	for _, b := range f.view(id).Messages[0].Content {
		for _, i := range b.Images {
			found = strings.HasSuffix(filepath.Dir(i.Path), "-images")
		}
	}
	if !found {
		t.Errorf("no image: %+v", f.view(id).Messages[0])
	}
}

// Readers that come at any time get every event once, in order.
func TestReadersMissNothing(t *testing.T) {
	f := setup(t)
	id := f.start("go")
	begin := f.view(id)
	stop := make(chan struct{})
	bad := make(chan string, 100)
	for range 4 {
		go func() {
			defer func() { bad <- "" }()
			for {
				select {
				case <-stop:
					return
				default:
				}
				v, err := f.View(t.Context(), f.Project, id)
				if err != nil {
					bad <- err.Error()
					return
				}
				// Snapshot and events together must hold each reply once.
				all := texts(v.Messages)
				events, _, ok := f.log.Since(v.LastEvent)
				if !ok {
					bad <- "events after the snapshot are gone"
					return
				}
				for _, e := range events {
					var d struct{ TextDelta string }
					json.Unmarshal(e.Data, &d)
					all += d.TextDelta
				}
				for _, n := range []string{"alpha", "beta", "gamma"} {
					if strings.Count(all, n) > 1 {
						bad <- "twice: " + n
						return
					}
				}
			}
		}()
	}
	for i, n := range []string{"alpha", "beta", "gamma"} {
		if i > 0 {
			f.send(id, "next", "sent")
		}
		f.Model.Say(t, n+strings.Repeat(" word", 100))
		f.process("idle")
	}
	close(stop)
	for range 4 {
		if s := <-bad; s != "" {
			t.Error(s)
			<-bad
		}
	}
	if got := texts(f.view(id).Messages); strings.Count(got, "word") != 300 {
		t.Error("the last snapshot is not complete")
	}
	_ = begin
}

// gohome removes a session without messages when it exits. The user still looks
// at it, with the cancelled message in the input box.
func TestAnEmptySessionStaysOpen(t *testing.T) {
	f := setup(t)
	f.idle = 30 * time.Millisecond
	id := f.start("wrong")
	f.Model.Begin(t, "some")
	f.must(f.Stop(f.Project, id))
	f.process("idle")
	f.refused(f.SetModel(id, "other"), CodeEmpty)
	time.Sleep(100 * time.Millisecond)
	f.idle = time.Hour
	f.send(id, "right", "sent")
	f.Model.Say(t, "ok")
	f.process("idle")
	if got := texts(f.view(id).Messages); got != "user:right|assistant:ok" {
		t.Error(got)
	}
}

func TestAKnownFolderDoesNotWaitForAList(t *testing.T) {
	slow := filepath.Join(t.TempDir(), "gohome")
	f := func(script string) {
		if err := os.WriteFile(slow, []byte("#!/bin/sh\n"+script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	f("sleep 1\n")
	x := NewIndex(gohome.Program{Path: slow}, nil)
	x.Add("a", "/project")
	done := make(chan struct{})
	go func() { x.List(t.Context()); close(done) }()
	time.Sleep(100 * time.Millisecond)
	start := time.Now()
	if folder, ok, err := x.Folder(t.Context(), "a"); !ok || err != nil || folder != "/project" {
		t.Error(folder, ok, err)
	}
	if d := time.Since(start); d > 300*time.Millisecond {
		t.Errorf("waited %s", d)
	}
	<-done
}
