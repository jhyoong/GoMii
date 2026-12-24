// Package test runs the real gohome with a fake model server, in a home folder
// of its own.
package test

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jhyoong/GoMii/internal/gohome"
)

const Wait = 6 * time.Second

// World is a home folder with gohome settings and a project folder.
type World struct {
	Home, Project string
	Gohome        gohome.Program
	Model         *Model
}

// New makes a world, and sets HOME to it. The gohome to test is
// $GOMII_TEST_GOHOME, or the one in PATH. Without one the test is skipped, but
// `make test-gohome` fails then.
func New(t testing.TB) *World {
	t.Helper()
	path := os.Getenv("GOMII_TEST_GOHOME")
	if path == "" {
		var err error
		if path, err = exec.LookPath("gohome"); err != nil {
			t.Skip("no gohome: set GOMII_TEST_GOHOME")
		}
	}
	w := &World{Home: dir(t), Project: dir(t), Gohome: gohome.Program{Path: path}, Model: startModel(t)}
	t.Setenv("HOME", w.Home)
	w.Settings(t, "main", "other")
	return w
}

// dir is a folder that a gohome which is still ending may write to.
func dir(t testing.TB) string {
	d, err := os.MkdirTemp("", "gomii-test-")
	if err == nil {
		d, err = filepath.EvalSymlinks(d)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for range 50 {
			if os.RemoveAll(d) == nil {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	})
	return d
}

// Settings writes gohome settings with these models. The first one is the default.
func (w *World) Settings(t testing.TB, models ...string) {
	t.Helper()
	config := map[string]any{}
	for _, m := range models {
		config[m] = map[string]any{
			"wire": "openai", "baseURL": w.Model.url, "modelName": m, "contextWindow": 100000,
			"headers": map[string]string{"X-Secret": "header-secret"},
		}
	}
	data, _ := json.Marshal(map[string]any{
		"defaultModel": models[0], "modelConfig": config, "retry": map[string]int{"maxRetries": 0},
	})
	dir := filepath.Join(w.Home, ".gohome")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// Model is a model server with the OpenAI protocol. Each request waits until
// the test gives its answer.
type Model struct {
	url     string
	answers chan []string

	mu       sync.Mutex
	requests []string
}

func startModel(t testing.TB) *Model {
	m := &Model{answers: make(chan []string)}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !strings.HasSuffix(r.URL.Path, "/chat/completions") {
			http.NotFound(w, r)
			return
		}
		m.mu.Lock()
		m.requests = append(m.requests, string(body))
		m.mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		for {
			select {
			case chunks := <-m.answers:
				for _, c := range chunks {
					if c == pause {
						w.(http.Flusher).Flush()
						time.Sleep(5 * time.Millisecond)
						continue
					}
					if c == hold { // the rest comes with the next answer
						w.(http.Flusher).Flush()
						break
					}
					if c == broken {
						http.Error(w, "the model is broken", http.StatusInternalServerError)
						return
					}
					io.WriteString(w, "data: "+c+"\n\n")
				}
				if chunks[len(chunks)-1] == hold {
					continue
				}
				io.WriteString(w, "data: [DONE]\n\n")
				return
			case <-r.Context().Done():
				return
			}
		}
	}))
	t.Cleanup(s.Close)
	m.url = s.URL
	return m
}

const (
	pause  = "pause"
	hold   = "hold"
	broken = "broken"
)

// Requests returns the bodies of all requests.
func (m *Model) Requests() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.requests...)
}

func (m *Model) answer(t testing.TB, chunks ...string) {
	t.Helper()
	select {
	case m.answers <- chunks:
	case <-time.After(Wait):
		t.Fatal("no model request to answer")
	}
}

func finish(reason string) string {
	return fmt.Sprintf(`{"choices":[{"index":0,"delta":{},"finish_reason":%q}],"usage":{"prompt_tokens":900,"completion_tokens":20}}`, reason)
}

func words(text string) (chunks []string) {
	for i, word := range strings.SplitAfter(text, " ") {
		data, _ := json.Marshal(word)
		chunks = append(chunks, fmt.Sprintf(`{"choices":[{"index":0,"delta":{"content":%s}}]}`, data))
		if i%8 == 7 {
			chunks = append(chunks, pause)
		}
	}
	return chunks
}

// Say answers with text, word by word.
func (m *Model) Say(t testing.TB, text string) {
	t.Helper()
	m.answer(t, append(words(text), finish("stop"))...)
}

// Begin answers with text and leaves the reply open. The next answer goes on with it.
func (m *Model) Begin(t testing.TB, text string) {
	t.Helper()
	m.answer(t, append(words(text), hold)...)
}

// Fail breaks the request.
func (m *Model) Fail(t testing.TB) {
	t.Helper()
	m.answer(t, broken)
}

// Call answers with text and one tool call.
func (m *Model) Call(t testing.TB, text, id, tool string, input any) {
	t.Helper()
	args, _ := json.Marshal(input)
	call, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"index": 0, "delta": map[string]any{
		"tool_calls": []any{map[string]any{"index": 0, "id": id, "type": "function",
			"function": map[string]string{"name": tool, "arguments": string(args)}}},
	}}}})
	chunks := []string{}
	if text != "" {
		chunks = words(text)
	}
	m.answer(t, append(chunks, string(call), finish("tool_calls"))...)
}

// Shell answers with a shell call that is on no whitelist.
func (m *Model) Shell(t testing.TB, id, command string) {
	t.Helper()
	m.Call(t, "", id, "shell", map[string]string{"command": command})
}

// PNG writes a small picture and returns its path.
func PNG(t testing.TB, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "picture.png")
	f, err := os.Create(path)
	if err == nil {
		defer f.Close()
		err = png.Encode(f, image.NewRGBA(image.Rect(0, 0, 8, 6)))
	}
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// Think answers with a thought and then text.
func (m *Model) Think(t testing.TB, thought, text string) {
	t.Helper()
	data, _ := json.Marshal(thought)
	chunks := []string{fmt.Sprintf(`{"choices":[{"index":0,"delta":{"reasoning_content":%s}}]}`, data)}
	m.answer(t, append(append(chunks, words(text)...), finish("stop"))...)
}
