package api

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jhyoong/GoMii/internal/auth"
	"github.com/jhyoong/GoMii/internal/config"
	"github.com/jhyoong/GoMii/internal/gohome"
	"github.com/jhyoong/GoMii/internal/runner"
	"github.com/jhyoong/GoMii/test"
)

const password = "correct horse battery"

// authFile is a file with the password. Making one is slow on purpose, so the
// tests share it.
var authFile = sync.OnceValue(func() []byte {
	dir, err := os.MkdirTemp("", "gomii-auth-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "auth.json")
	if err := auth.Open(path).SetPassword(password); err != nil {
		panic(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	return data
})

type fixture struct {
	*httptest.Server
	log     *runner.Log
	runner  *runner.Manager
	uploads string
	cookie  *http.Cookie
	key     string
}

func start(t *testing.T, https bool) *fixture {
	t.Helper()
	return startWith(t, https, nil, nil)
}

func startWith(t *testing.T, https bool, w *test.World, change func(*config.Config)) *fixture {
	t.Helper()
	path := filepath.Join(t.TempDir(), "auth.json")
	if err := os.WriteFile(path, authFile(), 0o600); err != nil {
		t.Fatal(err)
	}
	store := auth.Open(path)
	cfg := config.Config{Hosts: []string{"127.0.0.1"}, Projects: []string{"/code/app"}}
	if https {
		cfg.TLSCert, cfg.TLSKey = "cert", "key"
	}
	if change != nil {
		change(&cfg)
	}
	web := fstest.MapFS{
		"index.html":      {Data: []byte("<title>GoMii</title>")},
		"assets/app-1.js": {Data: []byte("app")},
	}
	f := &fixture{log: runner.NewLog(1 << 20)}
	program := gohome.Program{Path: "/no/gohome"}
	if w != nil {
		program, cfg.Projects = w.Gohome, []string{w.Project}
	}
	f.runner = runner.NewManager(program, f.log, time.Hour)
	f.uploads = filepath.Join(t.TempDir(), "uploads")
	f.Server = httptest.NewUnstartedServer(New(Options{
		Config: cfg, Auth: store, Gohome: program, Runner: f.runner, Events: f.log,
		Index: runner.NewIndex(program, cfg.Projects), Uploads: f.uploads, Web: web,
	}))
	if https { // browsers use HTTP/2 then, where deadlines work differently
		f.EnableHTTP2 = true
		f.StartTLS()
	} else {
		f.Start()
	}
	t.Cleanup(f.Close)
	return f
}

func (f *fixture) do(t *testing.T, method, path, body string, edit ...func(*http.Request)) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, f.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if f.cookie != nil {
		req.AddCookie(f.cookie)
	}
	if f.key != "" {
		req.Header.Set("X-GoMii-Key", f.key)
	}
	for _, e := range edit {
		e(req)
	}
	res, err := f.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

func (f *fixture) login(t *testing.T) *http.Cookie {
	t.Helper()
	res := f.do(t, "POST", "/api/login", `{"password":"`+password+`"}`)
	if res.StatusCode != http.StatusOK || len(res.Cookies()) != 1 {
		t.Fatalf("login: %s, %d cookies", res.Status, len(res.Cookies()))
	}
	f.cookie = res.Cookies()[0]
	var out struct{ Key string }
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil || out.Key == "" {
		t.Fatalf("no key: %v", err)
	}
	f.key = out.Key
	return f.cookie
}

func TestCookie(t *testing.T) {
	for _, https := range []bool{true, false} {
		c := start(t, https).login(t)
		if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Secure != https || c.Path != "/" || c.MaxAge <= 0 {
			t.Errorf("https %v: %+v", https, c)
		}
	}
}

func TestEverythingElseNeedsALogin(t *testing.T) {
	f := start(t, true)
	for _, path := range []string{"/api/state", "/api/projects", "/api/events", "/api/nothing", "/api/"} {
		if res := f.do(t, "GET", path, ""); res.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s: %s", path, res.Status)
		}
	}
	f.login(t)
	if res := f.do(t, "GET", "/api/state", ""); res.StatusCode != http.StatusOK {
		t.Errorf("after login: %s", res.Status)
	}
	if res := f.do(t, "GET", "/api/nothing", ""); res.StatusCode != http.StatusNotFound {
		t.Errorf("unknown path: %s", res.Status)
	}
}

func TestLoginFailures(t *testing.T) {
	f := start(t, true)
	if res := f.do(t, "POST", "/api/login", `nonsense`); res.StatusCode != http.StatusBadRequest {
		t.Errorf("bad JSON: %s", res.Status)
	}
	var res *http.Response
	for range 4 {
		res = f.do(t, "POST", "/api/login", `{"password":"wrong"}`)
		if len(res.Cookies()) != 0 {
			t.Fatal("got a cookie")
		}
		if res.StatusCode != http.StatusUnauthorized {
			break
		}
	}
	if res.StatusCode != http.StatusTooManyRequests || res.Header.Get("Retry-After") == "" {
		t.Errorf("many attempts: %s, Retry-After %q", res.Status, res.Header.Get("Retry-After"))
	}
}

func TestLogout(t *testing.T) {
	f := start(t, true)
	f.login(t)
	res := f.do(t, "POST", "/api/logout", "")
	if res.StatusCode != http.StatusNoContent || len(res.Cookies()) != 1 || res.Cookies()[0].MaxAge >= 0 {
		t.Errorf("logout: %s %v", res.Status, res.Cookies())
	}
	if res := f.do(t, "GET", "/api/state", ""); res.StatusCode != http.StatusUnauthorized {
		t.Errorf("the old cookie still works: %s", res.Status)
	}
}

// The browser sends the cookie to every HTTPS port of the host. Whoever gets it
// there must not be able to do anything with it.
func TestCookieAloneChangesNothing(t *testing.T) {
	f := start(t, true)
	f.login(t)
	key := f.key
	for _, bad := range []string{"", "wrong", f.cookie.Value} {
		f.key = bad
		for _, method := range []string{"POST", "PUT", "PATCH", "DELETE"} {
			if res := f.do(t, method, "/api/logout", ""); res.StatusCode != http.StatusUnauthorized {
				t.Errorf("%s with key %q: %s", method, bad, res.Status)
			}
		}
	}
	f.key = key
	if res := f.do(t, "POST", "/api/logout", ""); res.StatusCode != http.StatusNoContent {
		t.Errorf("with the key: %s", res.Status)
	}
}

func TestOtherHostsAndSites(t *testing.T) {
	f := start(t, true)
	f.login(t)
	res := f.do(t, "GET", "/", "", func(r *http.Request) { r.Host = "evil.example" })
	if res.StatusCode != http.StatusMisdirectedRequest {
		t.Errorf("other host: %s", res.Status)
	}
	res = f.do(t, "POST", "/api/logout", "", func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") })
	if res.StatusCode != http.StatusForbidden {
		t.Errorf("other site: %s", res.Status)
	}
}

func TestStaticFiles(t *testing.T) {
	f := start(t, true)
	for path, cache := range map[string]string{
		"/":                "no-cache",
		"/assets/app-1.js": "public, max-age=31536000, immutable",
	} {
		res := f.do(t, "GET", path, "")
		if res.StatusCode != http.StatusOK || res.Header.Get("Cache-Control") != cache {
			t.Errorf("%s: %s, Cache-Control %q", path, res.Status, res.Header.Get("Cache-Control"))
		}
		csp := res.Header.Get("Content-Security-Policy")
		if !strings.Contains(csp, "default-src 'self'") || !strings.Contains(csp, "frame-ancestors 'none'") {
			t.Errorf("%s: CSP %q", path, csp)
		}
		if res.Header.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s: no nosniff", path)
		}
	}
}

func TestWebAppNotBuilt(t *testing.T) {
	rec := httptest.NewRecorder()
	static(fstest.MapFS{}).ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "make") {
		t.Errorf("%d %q", rec.Code, rec.Body)
	}
}

func (f *fixture) lastEvent(t *testing.T) string {
	t.Helper()
	var state struct{ Process, LastEvent string }
	if err := json.NewDecoder(f.do(t, "GET", "/api/state", "").Body).Decode(&state); err != nil {
		t.Fatal(err)
	}
	if state.Process != "none" || state.LastEvent == "" {
		t.Fatalf("state: %+v", state)
	}
	return state.LastEvent
}

// stream reads events until n have come, or the server ends the stream.
func (f *fixture) stream(t *testing.T, after, lastEventID string, n int) (lines []string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	res := f.do(t, "GET", "/api/events?after="+after, "", func(r *http.Request) {
		*r = *r.WithContext(ctx)
		if lastEventID != "" {
			r.Header.Set("Last-Event-ID", lastEventID)
		}
	})
	if ct := res.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("%s, Content-Type %q", res.Status, ct)
	}
	scan := bufio.NewScanner(res.Body)
	for len(lines) < n && scan.Scan() {
		if text, ok := strings.CutPrefix(scan.Text(), "data: "); ok {
			lines = append(lines, text)
		} else if text, ok := strings.CutPrefix(scan.Text(), "event: "); ok {
			lines = append(lines, text)
		}
	}
	if ctx.Err() != nil {
		t.Fatalf("timeout, got %q", lines)
	}
	return lines
}

func TestEventStream(t *testing.T) {
	f := start(t, true)
	f.login(t)
	begin := f.lastEvent(t)
	f.log.Append(json.RawMessage(`1`))
	middle := f.lastEvent(t)
	go func() {
		time.Sleep(50 * time.Millisecond)
		f.log.Append(json.RawMessage(`2`))
	}()
	if got := strings.Join(f.stream(t, begin, "", 2), " "); got != "1 2" {
		t.Errorf("from the start: %q", got)
	}
	// A browser that reconnects keeps the old address and adds the header.
	if got := strings.Join(f.stream(t, begin, middle, 1), " "); got != "2" {
		t.Errorf("reconnect: %q", got)
	}
}

func TestEventStreamResets(t *testing.T) {
	f := start(t, true)
	f.login(t)
	if got := f.stream(t, "old-7", "", 5); len(got) != 2 || got[0] != "reset" {
		t.Errorf("got %q", got)
	}
}

func TestIdleEventStreamStaysOpen(t *testing.T) {
	old := heartbeat
	heartbeat = 50 * time.Millisecond
	t.Cleanup(func() { heartbeat = old })
	for _, https := range []bool{true, false} {
		f := start(t, https)
		f.login(t)
		if got := f.stream(t, f.lastEvent(t), "", 10); len(got) != 10 {
			t.Errorf("https %v: ended after %q", https, got)
		}
	}
}

func TestEventStreamEndsAfterLogout(t *testing.T) {
	old := heartbeat
	heartbeat = 20 * time.Millisecond
	t.Cleanup(func() { heartbeat = old })
	f := start(t, true)
	f.login(t)
	begin := f.lastEvent(t)
	time.AfterFunc(60*time.Millisecond, func() { f.do(t, "POST", "/api/logout", "") })
	got := f.stream(t, begin, "", 1<<20) // fails on a timeout if the stream stays open
	if len(got) == 0 || got[0] != "beat" {
		t.Errorf("no heartbeat: %q", got)
	}
}
