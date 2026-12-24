package api

import (
	"bytes"
	"context"
	"maps"
	"net/http"
	"sync"
	"time"
)

const repeatTime = 10 * time.Minute

// repeats answers a request that comes again with the first answer. A phone on
// bad Wi-Fi sends a request again when it did not get the answer, and a message
// must not reach the agent twice.
type repeats struct {
	mu   sync.Mutex
	seen map[string]*answer
}

type answer struct {
	at     time.Time
	ready  chan struct{} // closed when the rest is filled in
	code   int
	header http.Header
	body   bytes.Buffer
}

func (a *answer) Header() http.Header         { return a.header }
func (a *answer) Write(p []byte) (int, error) { return a.body.Write(p) }
func (a *answer) WriteHeader(code int)        { a.code = code }

// once runs a change to its end, also when the browser is gone.
func (s *server) once(next http.Handler) http.Handler {
	r := &repeats{seen: map[string]*answer{}}
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet || req.Method == http.MethodHead {
			next.ServeHTTP(w, req)
			return
		}
		a, first := r.find(req.Header.Get("X-GoMii-Request"), s.token(req)+" "+req.Method+" "+req.URL.Path)
		if first {
			func() {
				finished := false
				defer func() {
					if !finished { // next panicked
						a.code = http.StatusInternalServerError
					}
					close(a.ready)
				}()
				next.ServeHTTP(a, req.WithContext(context.WithoutCancel(req.Context())))
				finished = true
			}()
		}
		select {
		case <-a.ready:
		case <-req.Context().Done():
			return
		}
		maps.Copy(w.Header(), a.header)
		if a.code != 0 {
			w.WriteHeader(a.code)
		}
		w.Write(a.body.Bytes())
	})
}

func (r *repeats) find(id, request string) (a *answer, first bool) {
	a = &answer{at: time.Now(), ready: make(chan struct{}), header: http.Header{}}
	if id == "" {
		return a, true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	maps.DeleteFunc(r.seen, func(_ string, old *answer) bool { return time.Since(old.at) > repeatTime })
	key := id + " " + request
	if old := r.seen[key]; old != nil {
		return old, false
	}
	r.seen[key] = a
	return a, true
}
