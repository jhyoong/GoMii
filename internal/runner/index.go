package runner

import (
	"context"
	"path/filepath"
	"sync"
	"time"

	"github.com/jhyoong/GoMii/internal/gohome"
)

// Index knows the saved sessions of the allowed projects. gohome needs about a
// second to list thousands of sessions, so requests share one list.
type Index struct {
	gohome   gohome.Program
	projects map[string]string // real path to the path in the config

	listing sync.Mutex // held while gohome lists, so for a second or so. Lock it before mu

	mu     sync.Mutex
	read   time.Time
	list   []Listed
	folder map[string]string // session to the folder gohome knows it by
	real   map[string]string // folder to its real path
}

type Listed struct {
	gohome.Listing
	Project string `json:"-"` // as in the config
}

const listTime = time.Second

func NewIndex(program gohome.Program, projects []string) *Index {
	x := &Index{gohome: program, projects: map[string]string{}, folder: map[string]string{}, real: map[string]string{}}
	for _, p := range projects {
		x.projects[realPath(p)] = p
	}
	return x
}

func realPath(p string) string {
	if real, err := filepath.EvalSymlinks(p); err == nil {
		return real
	}
	return filepath.Clean(p)
}

// List returns the sessions of the allowed projects, newest first.
func (x *Index) List(ctx context.Context) ([]Listed, error) {
	x.listing.Lock()
	defer x.listing.Unlock()
	x.mu.Lock()
	old, read := x.list, x.read
	x.mu.Unlock()
	if time.Since(read) < listTime {
		return old, nil
	}
	start := time.Now()
	all, err := x.gohome.List(ctx)
	if err != nil {
		return nil, err
	}

	x.mu.Lock()
	defer x.mu.Unlock()
	list := []Listed{}
	for _, l := range all {
		real, ok := x.real[l.CWD]
		if !ok {
			real = realPath(l.CWD)
			x.real[l.CWD] = real
		}
		if project, ok := x.projects[real]; ok {
			list = append(list, Listed{l, project})
			x.folder[l.ID] = l.CWD
		}
	}
	x.list = list
	if x.read == read { // else it changed while gohome was listing
		x.read = start
	}
	return list, nil
}

// Folder returns the project folder of a session. ok is false when there is no
// such session in an allowed project.
func (x *Index) Folder(ctx context.Context, id string) (folder string, ok bool, err error) {
	if folder, ok = x.known(id); ok {
		return folder, true, nil
	}
	if _, err := x.List(ctx); err != nil {
		return "", false, err
	}
	folder, ok = x.known(id)
	return folder, ok, nil
}

func (x *Index) known(id string) (folder string, ok bool) {
	x.mu.Lock()
	defer x.mu.Unlock()
	folder, ok = x.folder[id]
	return folder, ok
}

// Add tells the index about a new session.
func (x *Index) Add(id, folder string) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.folder[id] = folder
	x.read = time.Time{}
}

// Project returns the config path of a project folder.
func (x *Index) Project(folder string) string { return x.projects[realPath(folder)] }

func (x *Index) Remove(id string) {
	x.mu.Lock()
	defer x.mu.Unlock()
	delete(x.folder, id)
	x.read = time.Time{}
}
