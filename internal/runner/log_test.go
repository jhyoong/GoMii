package runner

import (
	"encoding/json"
	"fmt"
	"testing"
)

func add(l *Log, n int) {
	for i := range n {
		l.Append(json.RawMessage(fmt.Sprintf(`{"n":%d}`, i)))
	}
}

func TestSinceGivesWhatWasMissed(t *testing.T) {
	l := NewLog(1000)
	start := l.Last()
	add(l, 3)
	events, _, ok := l.Since(start)
	if !ok || len(events) != 3 {
		t.Fatalf("ok %v, %d events", ok, len(events))
	}
	if string(events[0].Data) != `{"n":0}` || events[2].ID != l.Last() {
		t.Errorf("events: %+v", events)
	}
	events, _, ok = l.Since(events[1].ID)
	if !ok || len(events) != 1 || string(events[0].Data) != `{"n":2}` {
		t.Errorf("after the second: %v %+v", ok, events)
	}
}

func TestSinceWakesTheReader(t *testing.T) {
	l := NewLog(1000)
	_, more, _ := l.Since(l.Last())
	select {
	case <-more:
		t.Fatal("woken without an event")
	default:
	}
	add(l, 1)
	select {
	case <-more:
	default:
		t.Fatal("not woken")
	}
}

func TestOldEventsAreForgotten(t *testing.T) {
	l := NewLog(20) // room for two events of 7 bytes
	start := l.Last()
	add(l, 1)
	first := l.Last()
	add(l, 2)
	if _, _, ok := l.Since(start); ok {
		t.Error("the first event is gone, but Since says nothing is missing")
	}
	if events, _, ok := l.Since(first); !ok || len(events) != 2 {
		t.Errorf("ok %v, %d events", ok, len(events))
	}
}

func TestAnEventOverTheLimitIsKept(t *testing.T) {
	l := NewLog(3)
	start := l.Last()
	add(l, 1)
	if events, _, ok := l.Since(start); !ok || len(events) != 1 {
		t.Errorf("ok %v, %d events", ok, len(events))
	}
}

func TestUnknownIDs(t *testing.T) {
	l := NewLog(1000)
	add(l, 3)
	other := NewLog(1000) // as after a restart of GoMii
	add(other, 3)
	for _, id := range []string{"", "x", "1", other.Last(), l.epoch + "-4", l.epoch + "--1"} {
		if _, _, ok := l.Since(id); ok {
			t.Errorf("%q is accepted", id)
		}
	}
}

func TestEventsAfterASnapshotAreKept(t *testing.T) {
	l := NewLog(20) // room for two events
	add(l, 3)
	snapshot := l.Mark()
	add(l, 9)
	if events, _, ok := l.Since(snapshot); !ok || len(events) != 9 {
		t.Errorf("ok %v, %d events", ok, len(events))
	}
	l.Unmark()
	add(l, 1)
	if _, _, ok := l.Since(snapshot); ok {
		t.Error("the events are still kept")
	}
}
