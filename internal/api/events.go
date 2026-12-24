package api

import (
	"fmt"
	"net/http"
	"time"
)

var heartbeat = 15 * time.Second

// events streams the log. The browser starts at ?after=<id>; when it
// reconnects by itself it sends Last-Event-ID, which is newer.
func (s *server) events(w http.ResponseWriter, r *http.Request) {
	id := r.Header.Get("Last-Event-ID")
	if id == "" {
		id = r.URL.Query().Get("after")
	}
	w.Header().Set("Content-Type", "text/event-stream")
	out := http.NewResponseController(w)
	// send gives up on a phone that went away without closing the connection.
	// The deadline must be later than the next beat: when it passes, HTTP/2
	// ends the stream even if nothing is being written.
	send := func(format string, args ...any) bool {
		out.SetWriteDeadline(time.Now().Add(2 * heartbeat))
		_, err := fmt.Fprintf(w, format, args...)
		return err == nil && out.Flush() == nil
	}
	if !send("retry: 1000\n\n") { // browsers wait longer by themselves
		return
	}
	beat := time.NewTicker(heartbeat)
	defer beat.Stop()
	for {
		events, more, ok := s.log.Since(id)
		if !ok {
			send("event: reset\ndata: {}\n\n")
			return
		}
		for _, e := range events {
			if !send("id: %s\ndata: %s\n\n", e.ID, e.Data) {
				return
			}
			id = e.ID
		}
		select {
		case <-r.Context().Done():
			return
		case <-more:
		case <-beat.C:
			// The browser reconnects when it hears nothing for too long.
			// The login may have ended, for example by a new password.
			if !s.auth.Valid(s.token(r)) || !send("event: beat\ndata: {}\n\n") {
				return
			}
		}
	}
}
