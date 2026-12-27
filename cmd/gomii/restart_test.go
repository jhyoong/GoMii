package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jhyoong/GoMii/test"
)

// The test program is also the real gomii, so a test can kill it.
func TestMain(m *testing.M) {
	if os.Getenv("GOMII_TEST_MAIN") != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

type server struct {
	t           *testing.T
	address     string
	cookie, key string
	cmd         *exec.Cmd
}

// startServer starts gomii as its own process and logs in. A command starts it
// in another way.
func startServer(t *testing.T, w *test.World, command ...string) *server {
	t.Helper()
	s := &server{t: t, address: freeAddress(t)}
	dir := filepath.Join(w.Home, ".gomii")
	if err := gomii(t, dir, password+"\n", "passwd"); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "config.json"), fmt.Appendf(nil,
		`{"listen":%q,"hosts":["127.0.0.1"],"gohome":%q,"projects":[%q]}`, s.address, w.Gohome.Path, w.Project))
	if len(command) == 0 {
		command = []string{os.Args[0]}
	}
	s.cmd = exec.Command(command[0], command[1:]...)
	s.cmd.Env = append(os.Environ(), "GOMII_TEST_MAIN=1")
	if err := s.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.end(os.Kill) })
	for range 200 {
		if res, err := http.Get("http://" + s.address + "/api/state"); err == nil {
			res.Body.Close()
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	var out struct{ Key string }
	res := s.call("POST", "/api/login", map[string]string{"password": password}, &out)
	s.cookie, s.key = res.Cookies()[0].Name+"="+res.Cookies()[0].Value, out.Key
	return s
}

func (s *server) end(sig os.Signal) {
	if s.cmd.ProcessState == nil {
		s.cmd.Process.Signal(sig)
		s.cmd.Wait()
	}
}

func (s *server) call(method, path string, body, out any) *http.Response {
	s.t.Helper()
	data, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, "http://"+s.address+path, bytes.NewReader(data))
	req.Header.Set("Cookie", s.cookie)
	req.Header.Set("X-GoMii-Key", s.key)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer res.Body.Close()
	text, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 300 {
		s.t.Fatalf("%s %s: %s %s", method, path, res.Status, text)
	}
	if out != nil {
		if err := json.Unmarshal(text, out); err != nil {
			s.t.Fatalf("%v: %s", err, text)
		}
	}
	return res
}

func (s *server) create(w *test.World, text string) string {
	s.t.Helper()
	var out struct{ ID string }
	s.call("POST", "/api/sessions", map[string]string{"project": w.Project, "model": "main", "mode": "ask", "text": text}, &out)
	return out.ID
}

type view struct {
	State    string
	Messages json.RawMessage
	App      struct{ Process string }
}

func (s *server) wait(id string, fits func(view) bool) view {
	s.t.Helper()
	var v view
	for end := time.Now().Add(test.Wait); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		v = view{}
		s.call("GET", "/api/sessions/"+id, nil, &v)
		if fits(v) {
			return v
		}
	}
	s.t.Fatalf("timeout: %+v", v)
	return v
}

func TestARunSurvivesGoMii(t *testing.T) {
	for _, sig := range []os.Signal{os.Kill, syscall.SIGTERM} {
		t.Run(sig.String(), func(t *testing.T) {
			w := test.New(t)
			first := startServer(t, w)
			id := first.create(w, "go")
			w.Model.Begin(t, "before ")
			first.end(sig)

			// The run is at work without GoMii. The new GoMii can read it and stop others.
			second := startServer(t, w)
			second.wait(id, func(v view) bool { return v.State == "running" && v.App.Process == "none" })
			w.Model.Say(t, "after")
			v := second.wait(id, func(v view) bool { return v.State == "finished" })
			if !strings.Contains(string(v.Messages), "before after") {
				t.Errorf("%s", v.Messages)
			}
			second.call("POST", "/api/sessions/"+id+"/messages", map[string]string{"text": "more"}, nil)
			w.Model.Say(t, "yes")
			second.wait(id, func(v view) bool { return v.App.Process == "idle" })
		})
	}
}

func TestAnOpenApprovalSurvivesGoMii(t *testing.T) {
	w := test.New(t)
	first := startServer(t, w)
	id := first.create(w, "go")
	w.Model.Shell(t, "c1", "touch marker")
	first.wait(id, func(v view) bool { return v.App.Process == "waiting" })
	first.end(os.Kill)

	second := startServer(t, w)
	second.wait(id, func(v view) bool { return v.State == "parked" })
	second.call("POST", "/api/sessions/"+id+"/open", nil, nil)
	second.wait(id, func(v view) bool { return v.App.Process == "waiting" })
	var state struct{ Prompt struct{ ID string } }
	second.call("GET", "/api/state", nil, &state)
	second.call("POST", "/api/prompts/"+state.Prompt.ID, map[string]string{"decision": "allow"}, nil)
	w.Model.Say(t, "done")
	second.wait(id, func(v view) bool { return v.App.Process == "idle" })
	if _, err := os.Stat(filepath.Join(w.Project, "marker")); err != nil {
		t.Error(err)
	}
}

func TestABackgroundRunCanBeStopped(t *testing.T) {
	w := test.New(t)
	first := startServer(t, w)
	id := first.create(w, "go")
	w.Model.Begin(t, "some words")
	first.end(os.Kill)
	second := startServer(t, w)
	second.wait(id, func(v view) bool { return v.State == "running" })
	second.call("POST", "/api/sessions/"+id+"/stop", nil, nil)
	second.wait(id, func(v view) bool { return v.State != "running" })
}
