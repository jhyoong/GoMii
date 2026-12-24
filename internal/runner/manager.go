package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jhyoong/GoMii/internal/gohome"
)

const (
	joinDeltas = 50 * time.Millisecond
	replyTime  = 60 * time.Second
	closeTime  = 15 * time.Second
	stopTime   = 5 * time.Second
)

// Refused is a request that does not fit the state. Code is for the web app
// and Text for the user.
type Refused struct{ Code, Text string }

func (r *Refused) Error() string { return r.Text }

// Codes of Refused, next to the ones of gohome.
const (
	CodeBusy      = "busy"       // another session is running
	CodeBusyAsks  = "busy_asks"  // another session waits for an answer
	CodeRunning   = "running"    // this session is running
	CodeAnswered  = "answered"   // the prompt is not open any more
	CodeModelGone = "model_gone" // the settings do not have the session's model
	CodeEmpty     = "empty"      // the session has no messages, so it ends with its process
	CodeBroad     = gohome.CodeBroad
)

// Message is what the user wants to send. ID is set while it is in the queue.
type Message struct {
	ID     string   `json:"id,omitempty"`
	Text   string   `json:"text"`
	Images []string `json:"images,omitempty"` // absolute paths
}

// Prompt is an approval or a question that waits for the user.
type Prompt struct {
	ID      string          `json:"id"` // GoMii's own: gohome's ID can come twice
	Session string          `json:"session"`
	Request json.RawMessage `json:"request"`

	toolCall string // gohome's ID
	question bool
}

// State is what all browsers show. Each change is an event that holds all of it.
type State struct {
	Type          string               `json:"type"`    // "state"
	Process       string               `json:"process"` // none, starting, idle, running, waiting or closing
	Session       string               `json:"session,omitempty"`
	Model         string               `json:"model,omitempty"`
	Mode          string               `json:"mode,omitempty"`
	ContextWindow int                  `json:"contextWindow,omitempty"`
	Skills        []gohome.Skill       `json:"skills,omitempty"`
	Prompt        *Prompt              `json:"prompt,omitempty"`
	Steers        map[string]string    `json:"steers"`   // by session, not read by the model yet
	Queue         map[string][]Message `json:"queue"`    // by session
	Returned      map[string]string    `json:"returned"` // by session: text for the input box
	Error         string               `json:"error,omitempty"`
}

// View is a session as a browser loads it. The events after LastEvent belong
// on top of it. App is the state after the event AppEvent.
type View struct {
	gohome.Session
	LastEvent string `json:"lastEvent"`
	App       State  `json:"app"`
	AppEvent  string `json:"appEvent"`
	NextMode  string `json:"nextMode"` // the mode a new process starts in
}

// Manager owns the only gohome control process.
type Manager struct {
	gohome gohome.Program
	log    *Log
	idle   time.Duration

	// op is held by whoever may start or close the process. Lock it before mu.
	op sync.Mutex

	mu        sync.Mutex
	settled   *sync.Cond // the state of active changed
	active    *active
	starts    int    // how many processes were started
	phase     string // starting or closing, or ""
	err       string // why the last process ended
	prompts   int
	queued    int
	queue     map[string][]Message
	returned  map[string]string
	nextModel map[string]string // chosen by the user for the next process, by session
	nextMode  map[string]string
	images    map[string]map[string]string // by session: file name to path

	delta delta
}

// active is the process and the session it runs.
type active struct {
	*gohome.Control
	id, cwd  string
	mode     string
	running  bool // between an accepted message and run_end
	settling bool // after run_end, until the snapshot is read
	unsaved  bool // gohome could not write the session file
	prompt   *Prompt
	steers   map[string]string
	snapshot gohome.Session
	base     string // the last event that is in snapshot
	idle     *time.Timer
	done     chan struct{} // closed when gohome is gone
}

// delta is text of the model that was not sent on yet.
type delta struct {
	kind, session string
	text          strings.Builder
	timer         *time.Timer
}

func NewManager(program gohome.Program, events *Log, idle time.Duration) *Manager {
	m := &Manager{
		gohome: program, log: events, idle: idle,
		queue: map[string][]Message{}, returned: map[string]string{},
		nextModel: map[string]string{}, nextMode: map[string]string{},
		images: map[string]map[string]string{},
	}
	m.settled = sync.NewCond(&m.mu)
	return m
}

// ---- What the browsers see. The callers hold mu.

func (m *Manager) stateLocked() State {
	s := State{
		Type: "state", Process: "none", Error: m.err,
		Steers: map[string]string{}, Queue: maps.Clone(m.queue), Returned: maps.Clone(m.returned),
	}
	if a := m.active; a != nil {
		s.Session, s.Model, s.Mode = a.id, a.Ready.Model, a.mode
		s.ContextWindow, s.Skills = a.Ready.ContextWindow, a.Ready.Skills
		s.Prompt, s.Steers = a.prompt, maps.Clone(a.steers)
		switch {
		case a.prompt != nil:
			s.Process = "waiting"
		case a.running || a.settling:
			s.Process = "running"
		default:
			s.Process = "idle"
		}
	}
	if m.phase != "" {
		s.Process = m.phase
	}
	return s
}

func (m *Manager) publish() { m.emit(m.stateLocked()) }

// emit adds an event of GoMii itself.
func (m *Manager) emit(v any) {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err) // our own types only
	}
	m.append(data)
}

func (m *Manager) append(data json.RawMessage) {
	m.flush()
	m.log.Append(data)
}

// addDelta joins small pieces of text, so a phone gets 20 events a second at most.
func (m *Manager) addDelta(l gohome.Line) {
	d := &m.delta
	if d.text.Len() > 0 && (d.kind != l.Kind || d.session != l.Session) {
		m.flush()
	}
	if d.text.Len() == 0 {
		d.kind, d.session = l.Kind, l.Session
		d.timer = time.AfterFunc(joinDeltas, func() {
			m.mu.Lock()
			defer m.mu.Unlock()
			m.flush()
		})
	}
	d.text.WriteString(l.Text)
}

func (m *Manager) flush() {
	d := &m.delta
	if d.text.Len() == 0 {
		return
	}
	d.timer.Stop()
	m.log.Append(gohome.Delta(d.kind, d.session, d.text.String()))
	d.text.Reset()
}

// giveBack keeps text for the input box until a browser takes it.
func (m *Manager) giveBack(session, text string) {
	if old := m.returned[session]; old != "" {
		text = old + "\n" + text
	}
	if text != "" {
		m.returned[session] = text
	}
}

// State returns the state and the number of the last event in it.
func (m *Manager) State() (State, string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.flush()
	return m.stateLocked(), m.log.Last()
}

// View returns a session. It starts no process.
func (m *Manager) View(ctx context.Context, cwd, id string) (View, error) {
	for {
		m.mu.Lock()
		m.flush()
		v := View{App: m.stateLocked(), AppEvent: m.log.Last(), NextMode: m.nextMode[id]}
		if a := m.active; a != nil && a.id == id {
			v.Session, v.LastEvent = a.snapshot, a.base
			v.Model = a.Ready.Model
			m.addImages(id, v.Session)
			m.mu.Unlock()
			return v, nil
		}
		starts := m.starts
		m.mu.Unlock()

		s, err := m.gohome.Show(ctx, cwd, id)
		if err != nil {
			return v, err
		}
		m.mu.Lock()
		// If a process was started in between, its events can be in s already.
		same := starts == m.starts
		if model := m.nextModel[id]; model != "" {
			s.Model = model
		}
		m.addImages(id, s)
		m.mu.Unlock()
		if same {
			v.Session, v.LastEvent = s, v.AppEvent
			return v, nil
		}
	}
}

func (m *Manager) addImages(id string, s gohome.Session) {
	add := func(messages []gohome.Message) {
		for _, msg := range messages {
			for _, b := range msg.Content {
				m.addImage(id, b.Images)
			}
		}
	}
	add(s.Messages)
	for _, sub := range s.Subagents {
		add(sub.Messages)
	}
}

// addImage remembers images that gohome saved in the folder of the session.
func (m *Manager) addImage(id string, images []gohome.Image) {
	for _, i := range images {
		if !filepath.IsAbs(i.Path) || !strings.HasSuffix(filepath.Dir(i.Path), "-images") {
			continue
		}
		if m.images[id] == nil {
			m.images[id] = map[string]string{}
		}
		m.images[id][filepath.Base(i.Path)] = i.Path
	}
}

// Image returns the path of an image of a session, or "".
func (m *Manager) Image(ctx context.Context, cwd, id, name string) (string, error) {
	find := func() string {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.images[id][name]
	}
	if path := find(); path != "" {
		return path, nil
	}
	if _, err := m.View(ctx, cwd, id); err != nil {
		return "", err
	}
	return find(), nil
}

// ---- What gohome says. The calls come from the goroutine that reads stdout.

func (m *Manager) onLine(a *active, l gohome.Line) {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch {
	case l.Kind == "token_delta" || l.Kind == "thinking_delta":
		m.addDelta(l)
		return
	case l.Type == "approval_request" || l.Type == "question_request":
		m.prompts++
		a.prompt = &Prompt{
			ID: strconv.Itoa(m.starts) + "-" + strconv.Itoa(m.prompts), Session: l.Session, Request: l.Raw,
			toolCall: l.ID, question: l.Type == "question_request",
		}
		m.publish()
		return
	case l.Type == "steer_returned":
		delete(a.steers, l.Session)
		m.giveBack(a.id, l.Text)
		m.publish()
		return
	}

	m.addImage(a.id, l.Images)
	m.append(l.Raw)
	switch {
	case l.Kind == "steer_delivered":
		delete(a.steers, l.Session)
		m.publish()
	case l.Kind == "rewound":
		m.giveBack(a.id, l.Text)
		m.publish()
	case l.Kind == "notice" && strings.HasPrefix(l.Text, "session not saved"):
		a.unsaved = true
	case l.Type == "run_end":
		a.running, a.settling, a.prompt = false, true, nil
		m.publish()
		go m.settle(a, l.Outcome)
	}
}

// settle reads the session after a run. gohome promises that the file is
// complete then, and nothing changes it before the next message.
func (m *Manager) settle(a *active, outcome string) {
	m.mu.Lock()
	unsaved := a.unsaved
	m.mu.Unlock()
	var s gohome.Session
	err := errors.New("gohome could not save the session")
	if !unsaved {
		s, err = m.gohome.Show(context.Background(), a.cwd, a.id)
	}

	m.mu.Lock()
	if m.active != a { // it ended, so the next load reads the file
		m.mu.Unlock()
		return
	}
	a.settling = false
	if err == nil {
		m.flush()
		a.snapshot, a.base = s, m.log.Mark()
		if m.nextModel[a.id] == s.Model { // gohome has written it down
			delete(m.nextModel, a.id)
		}
	} else {
		log.Printf("session %s: keeping the old snapshot: %v", a.id, err)
	}
	m.startIdle(a)
	m.publish()
	m.settled.Broadcast()
	next := outcome == "done" && len(m.queue[a.id]) > 0
	m.mu.Unlock()

	if next {
		if _, err := m.Send(a.cwd, a.id, "", Message{}); err != nil {
			m.report(fmt.Errorf("the queue was not sent: %w", err))
		}
	}
}

func (m *Manager) onEnd(a *active, stderr string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if a.running {
		m.err = "gohome ended during the run."
		if stderr != "" {
			m.err += " " + stderr
		}
	}
	for _, text := range a.steers {
		m.giveBack(a.id, text)
	}
	if a.idle != nil {
		a.idle.Stop()
	}
	m.active = nil
	m.log.Unmark()
	m.publish()
	m.changed(a.id)
	m.settled.Broadcast()
	close(a.done)
}

// changed tells browsers that show the session to load it again.
func (m *Manager) changed(id string) { m.emit(map[string]string{"type": "changed", "session": id}) }

func (m *Manager) report(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.err = err.Error()
	m.publish()
}

// ---- Starting and closing. The callers hold op.

// startIdle closes the process after a while, so the TUI can open the session.
// The caller holds mu too.
func (m *Manager) startIdle(a *active) {
	if a.idle != nil {
		a.idle.Stop()
	}
	a.idle = time.AfterFunc(m.idle, func() {
		m.op.Lock()
		defer m.op.Unlock()
		m.mu.Lock()
		stale := m.active != a || a.running || a.settling || a.empty()
		m.mu.Unlock()
		if !stale {
			m.close(a)
		}
	})
}

// empty: gohome removes a session without messages when it exits. The caller
// holds mu.
func (a *active) empty() bool { return !a.running && len(a.snapshot.Messages) == 0 }

// waitSettled returns the active process, or nil, when it is not between two states.
func (m *Manager) waitSettled() *active {
	m.mu.Lock()
	defer m.mu.Unlock()
	for m.active != nil && m.active.settling {
		m.settled.Wait()
	}
	return m.active
}

func (m *Manager) close(a *active) error {
	m.mu.Lock()
	m.phase = "closing"
	m.publish()
	m.mu.Unlock()
	a.Close()
	var err error
	select {
	case <-a.done:
	case <-time.After(closeTime):
		err = errors.New("gohome does not exit. Stop it by hand")
	}
	m.mu.Lock()
	m.phase = ""
	m.publish()
	m.mu.Unlock()
	return err
}

// ensure returns the process of a session, and starts it when needed. id is ""
// for a new session.
func (m *Manager) ensure(cwd, id, model, mode string) (*active, error) {
	if a := m.waitSettled(); a != nil {
		if a.id == id {
			return a, nil
		}
		if err := m.busy(a); err != nil {
			return nil, err
		}
		if err := m.close(a); err != nil {
			return nil, err
		}
	}

	m.mu.Lock()
	m.phase, m.err = "starting", ""
	m.publish()
	if id != "" {
		model, mode = m.nextModel[id], m.nextMode[id]
	}
	m.mu.Unlock()
	a, err := m.start(cwd, id, model, mode)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.phase = ""
	if err != nil {
		m.publish()
		return nil, err
	}
	m.starts++
	m.active = a
	delete(m.nextMode, a.id) // a mode is for one process, so yolo does not stick
	m.flush()
	a.base = m.log.Mark()
	m.startIdle(a)
	m.publish()
	a.Follow(func(l gohome.Line) { m.onLine(a, l) }, func(stderr string) { m.onEnd(a, stderr) })
	return a, nil
}

func (m *Manager) busy(a *active) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch {
	case a.prompt != nil:
		return &Refused{CodeBusyAsks, "Another session waits for your answer."}
	case a.running:
		return &Refused{CodeBusy, "Another session is running."}
	}
	return nil
}

func (m *Manager) start(cwd, id, model, mode string) (*active, error) {
	ctx := context.Background()
	a := &active{cwd: cwd, mode: mode, steers: map[string]string{}, done: make(chan struct{})}
	if id != "" {
		// Before the start: a parked session runs at once and changes its file.
		var err error
		if a.snapshot, err = m.gohome.Show(ctx, cwd, id); err != nil {
			return nil, err
		}
		if model == "" {
			model = a.snapshot.Model
		}
	}
	models, _, err := m.gohome.Models(ctx, cwd)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(models, func(x gohome.Model) bool { return x.Name == model }) {
		return nil, &Refused{CodeModelGone, fmt.Sprintf("The model %q is not in the gohome settings. Pick another one.", model)}
	}
	if a.Control, err = m.gohome.Start(gohome.Options{CWD: cwd, Session: id, Model: model, Mode: mode}); err != nil {
		return nil, err
	}
	a.id, a.mode, a.running = a.Ready.SessionID, a.Ready.Mode, a.Ready.Parked
	if id == "" {
		a.snapshot = gohome.Session{ID: a.id, CWD: cwd, Model: model, Messages: []gohome.Message{}, Subagents: []gohome.Subagent{}}
	}
	return a, nil
}

// send sends one line and waits for the reply. accepted runs before gohome's
// next line is read, and holds mu.
func (m *Manager) send(a *active, kind string, fields map[string]any, accepted func()) gohome.Reply {
	got := make(chan gohome.Reply, 1)
	go a.Send(kind, fields, func(r gohome.Reply) {
		if r.OK {
			m.mu.Lock()
			accepted()
			m.mu.Unlock()
		}
		got <- r
	})
	select {
	case r := <-got:
		return r
	case <-time.After(replyTime):
		return gohome.Reply{Code: gohome.CodeGone, Error: "gohome does not answer."}
	}
}

func refusal(r gohome.Reply) error { return &Refused{r.Code, r.Error} }

// ---- What the user does.

// Send gives a message to a session: as a new message, as a steer for the run
// at work, or into the queue. subagent is "" for the session itself. It returns
// sent, steered or queued. With an empty message it sends the queue.
func (m *Manager) Send(cwd, id, subagent string, msg Message) (string, error) {
	m.op.Lock()
	defer m.op.Unlock()
	for {
		a := m.waitSettled()
		m.mu.Lock()
		running := a != nil && a.id == id && a.running
		m.mu.Unlock()
		if running {
			how, again, err := m.steer(a, subagent, msg)
			if again {
				continue // the run ended just now
			}
			return how, err
		}
		if subagent != "" {
			return "", &Refused{gohome.CodeIdle, "This subagent is not running any more."}
		}
		a, err := m.ensure(cwd, id, "", "")
		if err != nil {
			return "", err
		}
		r := m.message(a, msg)
		if r.OK {
			return "sent", nil
		}
		if r.Code != gohome.CodeRunning {
			return "", refusal(r)
		}
		// A parked session runs as soon as it is open. Steer it.
	}
}

// New starts a session with its first message and returns its ID.
func (m *Manager) New(cwd, model, mode string, msg Message) (string, error) {
	m.op.Lock()
	defer m.op.Unlock()
	a, err := m.ensure(cwd, "", model, mode)
	if err != nil {
		return "", err
	}
	if r := m.message(a, msg); !r.OK {
		m.close(a) // gohome removes a session without a message
		return "", refusal(r)
	}
	return a.id, nil
}

// message sends a user message, and what waits in the queue before it.
func (m *Manager) message(a *active, msg Message) gohome.Reply {
	m.mu.Lock()
	all := slices.Clone(m.queue[a.id])
	m.mu.Unlock()
	if msg.Text != "" || len(msg.Images) > 0 {
		all = append(all, msg)
	}
	var texts, images []string
	for _, q := range all {
		if q.Text != "" {
			texts = append(texts, q.Text)
		}
		images = append(images, q.Images...)
	}
	text := strings.Join(texts, "\n")
	return m.send(a, "user_message", map[string]any{"content": text, "images": images}, func() {
		a.running, m.err = true, ""
		a.idle.Stop()
		delete(m.queue, a.id)
		m.emit(map[string]string{"type": "user_message", "session": a.id, "text": text})
		m.publish()
		for _, path := range images { // gohome has read them
			os.Remove(path)
		}
	})
}

// steer gives a message to the run at work. again is true when the run is over.
func (m *Manager) steer(a *active, subagent string, msg Message) (how string, again bool, err error) {
	to := subagent
	if to == "" {
		to = a.id
	}
	r := gohome.Reply{Code: gohome.CodeWaiting}
	if len(msg.Images) == 0 { // a steer cannot carry images
		r = m.send(a, "steer", map[string]any{"content": msg.Text, "session_id": to}, func() {
			a.steers[to] = msg.Text
			m.publish()
		})
	}
	switch {
	case r.OK:
		return "steered", false, nil
	case r.Code == gohome.CodeWaiting && subagent != "":
		return "", false, &Refused{gohome.CodeWaiting, "A subagent takes one message without images at a time."}
	case r.Code == gohome.CodeIdle && subagent != "":
		return "", false, &Refused{gohome.CodeIdle, "This subagent is not running any more."}
	case r.Code == gohome.CodeIdle, r.Code == gohome.CodeGone:
		m.mu.Lock()
		defer m.mu.Unlock()
		// run_end was read before the reply, or gohome is gone.
		if a.running && m.active == a {
			return "", false, refusal(r)
		}
		return "", true, nil
	case r.Code != gohome.CodeWaiting:
		return "", false, refusal(r)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active != a || !a.running {
		return "", true, nil
	}
	m.queued++
	msg.ID = strconv.Itoa(m.queued)
	m.queue[a.id] = append(slices.Clone(m.queue[a.id]), msg)
	m.publish()
	return "queued", false, nil
}

// Open starts the process of a session. A parked one goes on.
func (m *Manager) Open(cwd, id string) error {
	m.op.Lock()
	defer m.op.Unlock()
	_, err := m.ensure(cwd, id, "", "")
	return err
}

// Stop ends the run of a session, also one in the background. It waits a moment
// for the end, so another session can start next.
func (m *Manager) Stop(cwd, id string) error {
	if a := m.of(id); a != nil {
		r := m.send(a, "cancel", nil, func() {})
		if !r.OK && r.Code != gohome.CodeIdle && r.Code != gohome.CodeGone {
			return refusal(r)
		}
		for end := time.Now().Add(stopTime); time.Now().Before(end) && m.busy(a) != nil; {
			time.Sleep(10 * time.Millisecond)
		}
		return nil
	}
	return m.gohome.Stop(context.Background(), cwd, id)
}

// Park closes the process at an open prompt. The session keeps the call.
func (m *Manager) Park(id string) error {
	m.op.Lock()
	defer m.op.Unlock()
	a := m.of(id)
	if a == nil {
		return nil
	}
	m.mu.Lock()
	asks := a.prompt != nil
	m.mu.Unlock()
	if !asks {
		return &Refused{CodeRunning, "This session does not wait for an answer now."}
	}
	return m.close(a)
}

func (m *Manager) Compact(cwd, id string) error {
	m.op.Lock()
	defer m.op.Unlock()
	a, err := m.ensure(cwd, id, "", "")
	if err != nil {
		return err
	}
	r := m.send(a, "compact", nil, func() {
		a.running, m.err = true, ""
		a.idle.Stop()
		m.publish()
	})
	if !r.OK {
		return refusal(r)
	}
	return nil
}

func (m *Manager) Delete(cwd, id string) error {
	m.op.Lock()
	defer m.op.Unlock()
	if a := m.waitSettled(); a != nil && a.id == id {
		if m.busy(a) != nil {
			return &Refused{CodeRunning, "Stop the run first."}
		}
		if err := m.close(a); err != nil {
			return err
		}
	}
	if err := m.gohome.Delete(context.Background(), cwd, id); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.queue, id)
	delete(m.returned, id)
	delete(m.nextModel, id)
	delete(m.nextMode, id)
	m.publish()
	m.changed(id)
	return nil
}

// SetMode changes the mode now, or for the next process of the session.
func (m *Manager) SetMode(id, mode string) error {
	m.op.Lock()
	defer m.op.Unlock()
	if a := m.of(id); a != nil {
		r := m.send(a, "set_mode", map[string]any{"mode": mode}, func() {
			a.mode = mode
			m.publish()
		})
		if !r.OK {
			return refusal(r)
		}
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextMode[id] = mode
	m.changed(id)
	return nil
}

// SetModel changes the model for the next message. A process keeps its model,
// so this closes it. The next one starts in the mode ask.
func (m *Manager) SetModel(id, model string) error {
	m.op.Lock()
	defer m.op.Unlock()
	if a := m.waitSettled(); a != nil && a.id == id && a.Ready.Model != model {
		if m.busy(a) != nil {
			return &Refused{CodeRunning, "Change the model after the run."}
		}
		m.mu.Lock()
		empty := a.empty()
		m.mu.Unlock()
		if empty {
			return &Refused{CodeEmpty, "This session has no messages yet. Start a new session to use another model."}
		}
		if err := m.close(a); err != nil {
			return err
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextModel[id] = model
	m.changed(id)
	return nil
}

func (m *Manager) of(id string) *active {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active != nil && m.active.id == id {
		return m.active
	}
	return nil
}

// Answer is what the user says to a prompt.
type Answer struct {
	Decision     string          `json:"decision"`
	Pattern      string          `json:"pattern"`
	AllowBroad   bool            `json:"allowBroad"`
	Content      string          `json:"content"`
	SudoPassword string          `json:"sudoPassword"`
	Answers      json.RawMessage `json:"answers"`
}

func (m *Manager) Answer(id string, in Answer) error {
	answered := &Refused{CodeAnswered, "This was already answered."}
	m.mu.Lock()
	a := m.active
	if a == nil || a.prompt == nil || a.prompt.ID != id {
		m.mu.Unlock()
		return answered
	}
	p := a.prompt
	m.mu.Unlock()

	kind, fields := "approval_response", map[string]any{"id": p.toolCall}
	if p.question {
		kind = "question_response"
	}
	for name, v := range map[string]string{
		"decision": in.Decision, "pattern": in.Pattern, "content": in.Content, "sudo_password": in.SudoPassword,
	} {
		if v != "" {
			fields[name] = v
		}
	}
	if in.AllowBroad {
		fields["allow_broad"] = true
	}
	if len(in.Answers) > 0 {
		fields["answers"] = in.Answers
	}
	r := m.send(a, kind, fields, func() {
		if a.prompt == p {
			a.prompt = nil
			m.publish()
		}
	})
	if r.Code == gohome.CodeStale || r.Code == gohome.CodeGone {
		return answered
	}
	if !r.OK {
		return refusal(r)
	}
	return nil
}

// EditQueue keeps the messages of the queue that are in list, with their new
// text. One that was sent in the meantime does not come back.
func (m *Manager) EditQueue(id string, list []Message) {
	m.mu.Lock()
	defer m.mu.Unlock()
	kept := []Message{}
	for _, q := range m.queue[id] {
		i := slices.IndexFunc(list, func(x Message) bool { return x.ID == q.ID })
		if i < 0 || list[i].Text == "" && len(q.Images) == 0 {
			for _, path := range q.Images {
				os.Remove(path)
			}
			continue
		}
		q.Text = list[i].Text
		kept = append(kept, q)
	}
	if len(kept) == 0 {
		delete(m.queue, id)
	} else {
		m.queue[id] = kept
	}
	m.publish()
}

// TakeReturned gives the text for the input box to the one browser that asks first.
func (m *Manager) TakeReturned(id string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	text := m.returned[id]
	if text != "" {
		delete(m.returned, id)
		m.publish()
	}
	return text
}

// Close lets go of the process when GoMii ends. A run goes on by itself.
func (m *Manager) Close() {
	m.mu.Lock()
	a := m.active
	m.mu.Unlock()
	if a != nil {
		a.Close()
	}
}
