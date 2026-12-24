package api

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jhyoong/GoMii/internal/config"
	"github.com/jhyoong/GoMii/internal/runner"
	"github.com/jhyoong/GoMii/test"
)

func real(t *testing.T, https bool, change func(*config.Config)) (*fixture, *test.World) {
	t.Helper()
	w := test.New(t)
	f := startWith(t, https, w, change)
	f.login(t)
	t.Cleanup(func() {
		s, _ := f.runner.State()
		if s.Session != "" {
			f.runner.Stop(w.Project, s.Session)
		}
		f.runner.Close()
	})
	return f, w
}

// call sends JSON and decodes the answer into out. It checks the status.
func (f *fixture) call(t *testing.T, method, path string, body any, want int, out any, edit ...func(*http.Request)) *http.Response {
	t.Helper()
	data, _ := json.Marshal(body)
	res := f.do(t, method, path, string(data), edit...)
	text, _ := io.ReadAll(res.Body)
	if res.StatusCode != want {
		t.Fatalf("%s %s: %s %s, want %d", method, path, res.Status, text, want)
	}
	if out != nil {
		if err := json.Unmarshal(text, out); err != nil {
			t.Fatalf("%s: %v in %s", path, err, text)
		}
	}
	return res
}

type m map[string]any

func (f *fixture) create(t *testing.T, w *test.World, text string) string {
	t.Helper()
	var out struct{ ID string }
	f.call(t, "POST", "/api/sessions", m{"project": w.Project, "model": "main", "mode": "ask", "text": text}, 200, &out)
	return out.ID
}

func (f *fixture) process(t *testing.T, want string) runner.State {
	t.Helper()
	for end := time.Now().Add(test.Wait); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		var s runner.State
		f.call(t, "GET", "/api/state", nil, 200, &s)
		if s.Process == want {
			return s
		}
	}
	t.Fatalf("the process does not get %s", want)
	return runner.State{}
}

func TestATaskOverHTTP(t *testing.T) {
	f, w := real(t, true, nil)
	id := f.create(t, w, "go")
	path := "/api/sessions/" + id
	w.Model.Shell(t, "c1", "touch marker")
	s := f.process(t, "waiting")
	var how struct{ Result string }
	f.call(t, "POST", path+"/messages", m{"text": "steer"}, 200, &how)
	if how.Result != "steered" {
		t.Error(how)
	}
	f.call(t, "POST", path+"/messages", m{"text": "later"}, 200, &how)
	if how.Result != "queued" {
		t.Error(how)
	}
	f.call(t, "PUT", "/api/queue", m{"session": id, "messages": []any{}}, 204, nil)
	f.call(t, "POST", "/api/prompts/"+s.Prompt.ID, m{"decision": "allow", "sudoPassword": "unused"}, 204, nil)
	res := f.call(t, "POST", "/api/prompts/"+s.Prompt.ID, m{"decision": "allow"}, 409, nil)
	if res.Header.Get(codeHeader) != runner.CodeAnswered {
		t.Error(res.Header)
	}
	w.Model.Say(t, "done")
	f.process(t, "idle")

	var view struct {
		Project, LastEvent string
		Messages           []any
		App                runner.State
	}
	f.call(t, "GET", path, nil, 200, &view)
	if view.Project != w.Project || len(view.Messages) != 5 || view.App.Process != "idle" || view.LastEvent == "" {
		t.Errorf("%+v", view)
	}
	var groups []struct {
		Project  string
		Total    int
		Sessions []struct{ ID, Title string }
	}
	f.call(t, "GET", "/api/sessions", nil, 200, &groups)
	if len(groups) != 1 || groups[0].Total != 1 || groups[0].Sessions[0].ID != id || groups[0].Sessions[0].Title != "go" {
		t.Errorf("%+v", groups)
	}
	f.call(t, "PATCH", path, m{"mode": "auto", "model": "other"}, 204, nil)
	f.call(t, "DELETE", path, nil, 204, nil)
	f.call(t, "GET", path, nil, 404, nil)
}

func TestProjectsShowNoSecrets(t *testing.T) {
	f, _ := real(t, true, nil)
	body, _ := io.ReadAll(f.do(t, "GET", "/api/projects", "").Body)
	if strings.Contains(string(body), "secret") || strings.Contains(string(body), "http://") {
		t.Errorf("settings leak: %s", body)
	}
	if !strings.Contains(string(body), `"models":[{"name":"main","contextWindow":100000},{"name":"other"`) {
		t.Errorf("%s", body)
	}
}

func TestOnlyAllowedProjects(t *testing.T) {
	f, w := real(t, true, nil)
	outside := t.TempDir()
	hidden, err := runner.NewManager(w.Gohome, runner.NewLog(1<<20), time.Hour).New(outside, "main", "ask", runner.Message{Text: "secret work"})
	if err != nil {
		t.Fatal(err)
	}
	w.Model.Say(t, "ok")
	body, _ := io.ReadAll(f.do(t, "GET", "/api/sessions", "").Body)
	if strings.Contains(string(body), hidden) {
		t.Error("the list shows a session of another folder")
	}
	for _, r := range [][2]string{{"GET", ""}, {"DELETE", ""}, {"PATCH", ""}, {"POST", "/messages"}, {"POST", "/open"}, {"POST", "/stop"}, {"GET", "/images/x.png"}} {
		f.call(t, r[0], "/api/sessions/"+hidden+r[1], m{}, 404, nil)
	}
	f.call(t, "POST", "/api/sessions", m{"project": outside, "model": "main", "mode": "ask", "text": "x"}, 404, nil)
	f.call(t, "GET", "/api/files?q=a&project="+outside, nil, 404, nil)
}

func TestYoloNeedsTheConfig(t *testing.T) {
	f, w := real(t, true, nil)
	f.call(t, "POST", "/api/sessions", m{"project": w.Project, "model": "main", "mode": "yolo", "text": "x"}, 403, nil)
	id := f.create(t, w, "go")
	f.call(t, "PATCH", "/api/sessions/"+id, m{"mode": "yolo"}, 403, nil)
	w.Model.Say(t, "ok")
	f.process(t, "idle")
}

func TestSudoPasswordNeedsHTTPS(t *testing.T) {
	f := start(t, false)
	f.login(t)
	f.call(t, "POST", "/api/prompts/1", m{"decision": "allow", "sudoPassword": "x"}, 403, nil)
}

func TestARepeatedRequestRunsOnce(t *testing.T) {
	f, w := real(t, true, nil)
	same := func(r *http.Request) { r.Header.Set("X-GoMii-Request", "abc") }
	ids := make([]string, 4)
	var wait sync.WaitGroup
	for i := range ids {
		wait.Go(func() {
			var out struct{ ID string }
			f.call(t, "POST", "/api/sessions", m{"project": w.Project, "model": "main", "mode": "ask", "text": "go"}, 200, &out, same)
			ids[i] = out.ID
		})
	}
	wait.Wait()
	for _, id := range ids {
		if id != ids[0] {
			t.Fatalf("several sessions: %v", ids)
		}
	}
	w.Model.Say(t, "ok")
	f.process(t, "idle")
	if n := len(w.Model.Requests()); n != 1 {
		t.Errorf("%d requests to the model", n)
	}
}

func TestImagesOverHTTP(t *testing.T) {
	f, w := real(t, true, nil)
	png, _ := os.ReadFile(test.PNG(t, t.TempDir()))
	var up struct{ ID string }
	text, _ := io.ReadAll(f.do(t, "POST", "/api/images", string(png)).Body)
	if err := json.Unmarshal(text, &up); err != nil {
		t.Fatalf("%s", text)
	}
	for _, bad := range []string{"../auth.json", "/etc/passwd", "", "AAAA.png"} {
		f.call(t, "POST", "/api/sessions", m{"project": w.Project, "model": "main", "mode": "ask", "images": []string{bad}}, 422, nil)
	}
	if res := f.do(t, "POST", "/api/images", "<svg xmlns='http://www.w3.org/2000/svg'/>"); res.StatusCode != http.StatusUnsupportedMediaType {
		t.Errorf("svg: %s", res.Status)
	}
	var out struct{ ID string }
	f.call(t, "POST", "/api/sessions", m{"project": w.Project, "model": "main", "mode": "ask", "images": []string{up.ID}}, 200, &out)
	w.Model.Say(t, "nice")
	f.process(t, "idle")
	if left, _ := os.ReadDir(f.uploads); len(left) != 0 {
		t.Errorf("uploads left: %v", left)
	}

	path := "/api/sessions/" + out.ID
	var view struct {
		Messages []struct {
			Content []struct{ Images []struct{ Path string } }
		}
	}
	f.call(t, "GET", path, nil, 200, &view)
	name := ""
	for _, b := range view.Messages[0].Content {
		for _, i := range b.Images {
			name = filepath.Base(i.Path)
		}
	}
	res := f.do(t, "GET", path+"/images/"+name, "")
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "image/") {
		t.Errorf("%s: %s %s", name, res.Status, res.Header.Get("Content-Type"))
	}
	for _, bad := range []string{"nothing.png", "..%2F..%2Fsettings.json", "%2Fetc%2Fpasswd"} {
		if res := f.do(t, "GET", path+"/images/"+bad, ""); res.StatusCode != 404 {
			t.Errorf("%s: %s", bad, res.Status)
		}
	}
}

func TestFiles(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"main.go", "cmd/main_test.go", "docs/domain.md", ".git/main", "node_modules/main.js"} {
		os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o700)
		os.WriteFile(filepath.Join(dir, name), nil, 0o600)
	}
	f := startWith(t, true, nil, func(c *config.Config) { c.Projects = []string{dir} })
	f.login(t)
	var got []string
	f.call(t, "GET", "/api/files?q=Main&project="+dir, nil, 200, &got)
	if s := strings.Join(got, " "); s != "main.go cmd/main_test.go docs/domain.md" {
		t.Error(s)
	}
}

func TestLongAnswersAreCompressed(t *testing.T) {
	f, w := real(t, true, nil)
	id := f.create(t, w, strings.Repeat("long ", 2000))
	w.Model.Say(t, "ok")
	f.process(t, "idle")
	res := f.do(t, "GET", "/api/sessions/"+id, "", func(r *http.Request) { r.Header.Set("Accept-Encoding", "gzip") })
	if body, _ := io.ReadAll(res.Body); res.Header.Get("Content-Encoding") != "gzip" || len(body) > 5000 {
		t.Errorf("%q, %d bytes", res.Header.Get("Content-Encoding"), len(body))
	}
	var view struct{ Messages []any }
	f.call(t, "GET", "/api/sessions/"+id, nil, 200, &view)
}
