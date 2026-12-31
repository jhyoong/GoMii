package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jhyoong/GoMii/test"
)

// TestContainerStop runs docker/run.sh, which ends every gohome it can see.
// It therefore runs only alone in a container: make test-container-stop.
func TestContainerStop(t *testing.T) {
	if os.Getenv("GOMII_TEST_STOP") == "" || os.Getenv("GOMII_CONTAINER") != "1" {
		t.Skip("run it with `make test-container-stop`")
	}
	bin := t.TempDir()
	if err := os.Symlink(os.Args[0], filepath.Join(bin, "gomii")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	start := func(t *testing.T, w *test.World) *server {
		// A gohome that is left would keep the model server open for minutes.
		t.Cleanup(func() { exec.Command("pkill", "-KILL", "-x", "gohome").Run() })
		return startServer(t, w, "sh", "../../docker/run.sh")
	}

	t.Run("an approval is parked", func(t *testing.T) {
		w := test.New(t)
		first := start(t, w)
		id := first.create(w, "go")
		w.Model.Shell(t, "c1", "touch marker")
		first.wait(id, func(v view) bool { return v.App.Process == "waiting" })
		first.end(syscall.SIGTERM)
		s, err := w.Gohome.Show(t.Context(), w.Project, id)
		if err != nil || s.State != "parked" {
			t.Fatalf("state %q, %v", s.State, err)
		}

		second := start(t, w)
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
		second.end(syscall.SIGTERM)
	})

	t.Run("a run is cancelled", func(t *testing.T) {
		w := test.New(t)
		first := start(t, w)
		id := first.create(w, "go")
		w.Model.Begin(t, "before ")
		first.end(syscall.SIGTERM)
		s, err := w.Gohome.Show(t.Context(), w.Project, id)
		if err != nil || s.State != "finished" || len(s.Messages) == 0 || s.Messages[0].Content[0].Text != "go" {
			t.Fatalf("%+v, %v", s, err)
		}
		list, err := w.Gohome.List(t.Context())
		if err != nil || len(list) != 1 || list[0].Live {
			t.Fatalf("%+v, %v", list, err)
		}

		second := start(t, w)
		second.call("POST", "/api/sessions/"+id+"/messages", map[string]string{"text": "more"}, nil)
		w.Model.Say(t, "yes")
		v := second.wait(id, func(v view) bool { return v.App.Process == "idle" })
		if !strings.Contains(string(v.Messages), "yes") {
			t.Errorf("%s", v.Messages)
		}
		second.end(syscall.SIGTERM)
	})

	t.Run("a stuck gohome does not block", func(t *testing.T) {
		t.Setenv("GOMII_STOP_SECONDS", "2")
		w := test.New(t)
		s := start(t, w)
		s.create(w, "go")
		w.Model.Begin(t, "before ")
		if err := exec.Command("pkill", "-STOP", "-x", "gohome").Run(); err != nil {
			t.Fatal(err)
		}
		begin := time.Now()
		s.end(syscall.SIGTERM)
		if took := time.Since(begin); took < 2*time.Second || took > 10*time.Second {
			t.Errorf("the stop took %s", took)
		}
	})
}
