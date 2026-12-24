package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"sync"

	"github.com/jhyoong/GoMii/internal/gohome"
	"github.com/jhyoong/GoMii/internal/runner"
)

const maxBody = 2 << 20

// The web app gets the code of a refusal in this header, and the text as body.
const codeHeader = "X-GoMii-Code"

// refuse sends an error of the runner. The texts of gohome are for the user.
func (s *server) refuse(w http.ResponseWriter, err error) {
	var refused *runner.Refused
	var failed *gohome.Error
	switch {
	case errors.As(err, &refused):
		w.Header().Set(codeHeader, refused.Code)
		code := http.StatusConflict
		if refused.Code == gohome.CodeInvalid {
			code = http.StatusUnprocessableEntity
		}
		fail(w, code, refused.Text)
	case errors.As(err, &failed):
		fail(w, http.StatusUnprocessableEntity, "gohome: "+failed.Text)
	default:
		internal(w, err)
	}
}

func (s *server) read(w http.ResponseWriter, r *http.Request, into any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(into); err != nil {
		fail(w, http.StatusBadRequest, "The request is not valid.")
		return false
	}
	return true
}

// done answers a change that has nothing to tell.
func (s *server) done(w http.ResponseWriter, err error) {
	if err != nil {
		s.refuse(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// session finds the folder of the session in the path. Sessions of other
// folders do not exist for the browser.
func (s *server) session(next func(w http.ResponseWriter, r *http.Request, folder, id string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		folder, ok, err := s.index.Folder(r.Context(), id)
		if err != nil {
			s.refuse(w, err)
			return
		}
		if !ok {
			fail(w, http.StatusNotFound, "There is no such session in your projects.")
			return
		}
		next(w, r, folder, id)
	}
}

func (s *server) state(w http.ResponseWriter, r *http.Request) {
	state, last := s.runner.State()
	reply(w, r, struct {
		runner.State
		LastEvent string `json:"lastEvent"`
	}{state, last})
}

func (s *server) projects(w http.ResponseWriter, r *http.Request) {
	type project struct {
		Path         string         `json:"path"`
		Name         string         `json:"name"`
		Models       []gohome.Model `json:"models"`
		DefaultModel string         `json:"defaultModel"`
		Error        string         `json:"error,omitempty"`
	}
	list := make([]project, len(s.cfg.Projects))
	var wait sync.WaitGroup
	for i, p := range s.cfg.Projects {
		wait.Go(func() {
			list[i] = project{Path: p, Name: filepath.Base(p), Models: []gohome.Model{}}
			models, standard, err := s.gohome.Models(r.Context(), p)
			if err != nil {
				list[i].Error = err.Error()
				return
			}
			list[i].Models, list[i].DefaultModel = models, standard
		})
	}
	wait.Wait()
	reply(w, r, map[string]any{"projects": list, "allowYolo": s.cfg.AllowYolo, "https": s.cfg.HTTPS()})
}

// sessions lists the newest sessions of each project, and all that wait or run.
func (s *server) sessions(w http.ResponseWriter, r *http.Request) {
	limit, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil || limit < 1 {
		limit = 20
	}
	all, err := s.index.List(r.Context())
	if err != nil {
		s.refuse(w, err)
		return
	}
	type group struct {
		Project  string          `json:"project"`
		Total    int             `json:"total"`
		Sessions []runner.Listed `json:"sessions"`
	}
	groups := make([]group, len(s.cfg.Projects))
	for i, p := range s.cfg.Projects {
		groups[i] = group{Project: p, Sessions: []runner.Listed{}}
	}
	for _, l := range all {
		g := &groups[slices.Index(s.cfg.Projects, l.Project)]
		g.Total++
		if len(g.Sessions) < limit || l.Live || l.Parked {
			g.Sessions = append(g.Sessions, l)
		}
	}
	reply(w, r, groups)
}

func (s *server) view(w http.ResponseWriter, r *http.Request, folder, id string) {
	v, err := s.runner.View(r.Context(), folder, id)
	if err != nil {
		s.refuse(w, err)
		return
	}
	reply(w, r, struct {
		runner.View
		Project string `json:"project"`
	}{v, s.index.Project(folder)})
}

func (s *server) delete(w http.ResponseWriter, r *http.Request, folder, id string) {
	err := s.runner.Delete(folder, id)
	if err == nil {
		s.index.Remove(id)
	}
	s.done(w, err)
}

func (s *server) modeOK(w http.ResponseWriter, mode string) bool {
	switch mode {
	case "ask", "auto":
		return true
	case "yolo":
		if s.cfg.AllowYolo {
			return true
		}
		fail(w, http.StatusForbidden, `Yolo mode is off. "allowYolo" in config.json turns it on.`)
		return false
	}
	fail(w, http.StatusBadRequest, "The mode must be ask, auto or yolo.")
	return false
}

type message struct {
	Text     string   `json:"text"`
	Images   []string `json:"images"`
	Subagent string   `json:"subagent"`
}

func (s *server) message(w http.ResponseWriter, in message) (runner.Message, bool) {
	images, err := s.uploaded(in.Images)
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, err.Error())
		return runner.Message{}, false
	}
	return runner.Message{Text: in.Text, Images: images}, true
}

func (s *server) create(w http.ResponseWriter, r *http.Request) {
	var in struct {
		message
		Project, Model, Mode string
	}
	if !s.read(w, r, &in) || !s.modeOK(w, in.Mode) {
		return
	}
	if !slices.Contains(s.cfg.Projects, in.Project) {
		fail(w, http.StatusNotFound, "This folder is not in the config.")
		return
	}
	msg, ok := s.message(w, in.message)
	if !ok {
		return
	}
	id, err := s.runner.New(in.Project, in.Model, in.Mode, msg)
	if err != nil {
		s.refuse(w, err)
		return
	}
	s.index.Add(id, in.Project)
	reply(w, r, map[string]string{"id": id})
}

func (s *server) send(w http.ResponseWriter, r *http.Request, folder, id string) {
	var in message
	if !s.read(w, r, &in) {
		return
	}
	msg, ok := s.message(w, in)
	if !ok {
		return
	}
	how, err := s.runner.Send(folder, id, in.Subagent, msg)
	if err != nil {
		s.refuse(w, err)
		return
	}
	reply(w, r, map[string]string{"result": how})
}

func (s *server) change(w http.ResponseWriter, r *http.Request, _, id string) {
	var in struct{ Model, Mode string }
	if !s.read(w, r, &in) || in.Mode != "" && !s.modeOK(w, in.Mode) {
		return
	}
	var err error
	if in.Model != "" {
		err = s.runner.SetModel(id, in.Model)
	}
	if err == nil && in.Mode != "" {
		err = s.runner.SetMode(id, in.Mode)
	}
	s.done(w, err)
}

func (s *server) answer(w http.ResponseWriter, r *http.Request) {
	var in runner.Answer
	if !s.read(w, r, &in) {
		return
	}
	if in.SudoPassword != "" && !s.cfg.HTTPS() {
		fail(w, http.StatusForbidden, "GoMii takes a sudo password over HTTPS only.")
		return
	}
	s.done(w, s.runner.Answer(r.PathValue("id"), in))
}

func (s *server) queue(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Session  string
		Messages []runner.Message
	}
	if !s.read(w, r, &in) {
		return
	}
	s.runner.EditQueue(in.Session, in.Messages)
	s.done(w, nil)
}

func (s *server) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/state", s.state)
	mux.HandleFunc("GET /api/projects", s.projects)
	mux.HandleFunc("GET /api/files", s.files)
	mux.HandleFunc("GET /api/sessions", s.sessions)
	mux.HandleFunc("POST /api/sessions", s.create)
	mux.HandleFunc("GET /api/sessions/{id}", s.session(s.view))
	mux.HandleFunc("PATCH /api/sessions/{id}", s.session(s.change))
	mux.HandleFunc("DELETE /api/sessions/{id}", s.session(s.delete))
	mux.HandleFunc("POST /api/sessions/{id}/messages", s.session(s.send))
	mux.HandleFunc("GET /api/sessions/{id}/images/{name}", s.session(s.image))
	for name, do := range map[string]func(folder, id string) error{
		"open":    s.runner.Open,
		"stop":    s.runner.Stop,
		"park":    func(_, id string) error { return s.runner.Park(id) },
		"compact": s.runner.Compact,
	} {
		mux.HandleFunc("POST /api/sessions/{id}/"+name, s.session(func(w http.ResponseWriter, r *http.Request, folder, id string) {
			s.done(w, do(folder, id))
		}))
	}
	// The text of a cancelled message goes to the one browser that asks first.
	mux.HandleFunc("POST /api/sessions/{id}/returned", s.session(func(w http.ResponseWriter, r *http.Request, _, id string) {
		reply(w, r, map[string]string{"text": s.runner.TakeReturned(id)})
	}))
	mux.HandleFunc("POST /api/prompts/{id}", s.answer)
	mux.HandleFunc("PUT /api/queue", s.queue)
	mux.HandleFunc("POST /api/images", s.upload)
}
