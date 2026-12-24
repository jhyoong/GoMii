package api

import (
	"bytes"
	"cmp"
	"context"
	"io/fs"
	"net/http"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	maxFiles   = 20
	searchTime = 5 * time.Second
)

// files finds file names for the @ in the input box.
func (s *server) files(w http.ResponseWriter, r *http.Request) {
	project := r.URL.Query().Get("project")
	if !slices.Contains(s.cfg.Projects, project) {
		fail(w, http.StatusNotFound, "This folder is not in the config.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), searchTime)
	defer cancel()
	reply(w, r, best(projectFiles(ctx, project), r.URL.Query().Get("q")))
}

// projectFiles lists what git knows and what it does not ignore. Without git it
// walks the folder.
func projectFiles(ctx context.Context, project string) []string {
	// fsmonitor could start a program that the project names.
	out, err := exec.CommandContext(ctx, "git", "-c", "core.fsmonitor=false", "-C", project,
		"ls-files", "-z", "--cached", "--others", "--exclude-standard").Output()
	if err == nil {
		return strings.Split(string(bytes.TrimSuffix(out, []byte{0})), "\x00")
	}
	var list []string
	filepath.WalkDir(project, func(p string, d fs.DirEntry, err error) error {
		switch {
		case ctx.Err() != nil:
			return fs.SkipAll
		case err != nil:
			return nil // a folder that cannot be read
		case d.IsDir() && p != project && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules"):
			return fs.SkipDir
		case d.Type().IsRegular():
			if rel, err := filepath.Rel(project, p); err == nil {
				list = append(list, rel)
			}
		}
		return nil
	})
	return list
}

// best returns the files that fit q, in the order of gohome's own search.
func best(files []string, q string) []string {
	q = strings.ToLower(q)
	type found struct {
		file  string
		score int
	}
	var all []found
	for _, f := range files {
		whole := strings.ToLower(f)
		name := path.Base(whole)
		switch {
		case f == "":
		case name == q:
			all = append(all, found{f, 0})
		case strings.HasPrefix(name, q):
			all = append(all, found{f, 1})
		case strings.Contains(name, q):
			all = append(all, found{f, 2})
		case strings.Contains(whole, q):
			all = append(all, found{f, 3})
		}
	}
	slices.SortFunc(all, func(a, b found) int {
		return cmp.Or(a.score-b.score, len(a.file)-len(b.file), strings.Compare(a.file, b.file))
	})
	out := []string{}
	for _, f := range all[:min(len(all), maxFiles)] {
		out = append(out, f.file)
	}
	return out
}
