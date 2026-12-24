// Package runner will own the gohome process. For now it has the event log.
package runner

import (
	"crypto/rand"
	"encoding/json"
	"strconv"
	"strings"
	"sync"
)

type Event struct {
	ID   string
	Data json.RawMessage // one line
}

// Log numbers the events for the browsers and keeps the newest ones, so a
// phone that reconnects gets exactly what it missed.
//
// An ID is "<epoch>-<number>". The epoch is new for each start of GoMii:
// numbers start at 1 again then, and an old one must not be taken for a new one.
type Log struct {
	epoch    string
	maxBytes int

	mu     sync.Mutex
	last   uint64 // number of the newest event
	events []Event
	bytes  int
	more   chan struct{} // closed when an event is added
}

func NewLog(maxBytes int) *Log {
	return &Log{epoch: rand.Text()[:8], maxBytes: maxBytes, more: make(chan struct{})}
}

func (l *Log) id(n uint64) string { return l.epoch + "-" + strconv.FormatUint(n, 10) }

func (l *Log) Append(data json.RawMessage) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.last++
	l.events = append(l.events, Event{l.id(l.last), data})
	l.bytes += len(data)
	for l.bytes > l.maxBytes && len(l.events) > 1 {
		l.bytes -= len(l.events[0].Data)
		l.events[0] = Event{} // free the data
		l.events = l.events[1:]
	}
	close(l.more)
	l.more = make(chan struct{})
}

// Last is the ID of the newest event. Before the first event it is number 0.
func (l *Log) Last() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.id(l.last)
}

// Since returns the events after id, and a channel that closes when there are
// more. ok is false when some of them are gone or the ID is unknown: the
// browser must load everything again.
func (l *Log) Since(id string) (events []Event, more <-chan struct{}, ok bool) {
	epoch, number, _ := strings.Cut(id, "-")
	n, err := strconv.ParseUint(number, 10, 64)
	l.mu.Lock()
	defer l.mu.Unlock()
	oldest := l.last - uint64(len(l.events)) // the event before the first one kept
	if err != nil || epoch != l.epoch || n > l.last || n < oldest {
		return nil, nil, false
	}
	return append(events, l.events[n-oldest:]...), l.more, true
}
