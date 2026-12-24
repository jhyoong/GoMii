package api

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

const (
	maxImage   = 20 << 20 // gohome's own limit
	uploadTime = 24 * time.Hour
)

// The types gohome takes.
var imageTypes = map[string]string{
	"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif", "image/webp": ".webp",
}

var uploadName = regexp.MustCompile(`^[A-Z0-9]+\.(png|jpg|gif|webp)$`)

func (s *server) upload(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxImage))
	if err != nil {
		var big *http.MaxBytesError
		if errors.As(err, &big) {
			fail(w, http.StatusRequestEntityTooLarge, "An image can have 20 MB at most.")
			return
		}
		fail(w, http.StatusBadRequest, "The image did not arrive completely.")
		return
	}
	ext, ok := imageTypes[http.DetectContentType(data)]
	if !ok {
		fail(w, http.StatusUnsupportedMediaType, "Use a PNG, JPEG, GIF or WebP image.")
		return
	}
	if err := os.MkdirAll(s.uploads, 0o700); err != nil {
		internal(w, err)
		return
	}
	s.removeOldUploads()
	name := rand.Text() + ext
	if err := os.WriteFile(filepath.Join(s.uploads, name), data, 0o600); err != nil {
		internal(w, err)
		return
	}
	reply(w, r, map[string]string{"id": name})
}

// removeOldUploads deletes images that were never sent.
func (s *server) removeOldUploads() {
	entries, _ := os.ReadDir(s.uploads)
	for _, e := range entries {
		if info, err := e.Info(); err == nil && uploadName.MatchString(e.Name()) && time.Since(info.ModTime()) > uploadTime {
			os.Remove(filepath.Join(s.uploads, e.Name()))
		}
	}
}

// uploaded returns the paths of uploaded images.
func (s *server) uploaded(ids []string) ([]string, error) {
	var paths []string
	for _, id := range ids {
		path := filepath.Join(s.uploads, id)
		if !uploadName.MatchString(id) {
			return nil, fmt.Errorf("the image %q is not valid", id)
		}
		if _, err := os.Stat(path); err != nil {
			return nil, errors.New("an image is gone. Add it again")
		}
		paths = append(paths, path)
	}
	return paths, nil
}

// image sends an image of a session. The name comes from the browser, so it is
// only looked up, never made into a path.
func (s *server) image(w http.ResponseWriter, r *http.Request, folder, id string) {
	path, err := s.runner.Image(r.Context(), folder, id, r.PathValue("name"))
	if err != nil {
		s.refuse(w, err)
		return
	}
	if path == "" {
		fail(w, http.StatusNotFound, "There is no such image.")
		return
	}
	f, err := os.Open(path)
	if err != nil {
		fail(w, http.StatusNotFound, "There is no such image.")
		return
	}
	defer f.Close()
	head := make([]byte, 512)
	n, _ := io.ReadFull(f, head)
	kind := http.DetectContentType(head[:n])
	if _, ok := imageTypes[kind]; !ok {
		fail(w, http.StatusNotFound, "There is no such image.")
		return
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	http.ServeContent(w, r, "", time.Time{}, f)
}
