// Package api has the HTTP handlers.
package api

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"math"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jhyoong/GoMii/internal/auth"
	"github.com/jhyoong/GoMii/internal/config"
	"github.com/jhyoong/GoMii/internal/gohome"
	"github.com/jhyoong/GoMii/internal/runner"
)

// Images only from GoMii itself: a remote image in the model's text could
// carry data out. blob: is a picture the user is about to send.
const csp = "default-src 'self'; img-src 'self' blob:; base-uri 'none'; form-action 'self'; frame-ancestors 'none'; object-src 'none'"

type server struct {
	cfg     config.Config
	auth    *auth.Store
	gohome  gohome.Program
	runner  *runner.Manager
	index   *runner.Index
	log     *runner.Log
	uploads string
}

// Options are the parts the handlers use.
type Options struct {
	Config  config.Config
	Auth    *auth.Store
	Gohome  gohome.Program
	Runner  *runner.Manager
	Index   *runner.Index
	Events  *runner.Log
	Uploads string // folder for images until gohome has read them
	Web     fs.FS  // the built web app
}

// New returns the handler for everything GoMii serves.
func New(o Options) http.Handler {
	s := &server{
		cfg: o.Config, auth: o.Auth, gohome: o.Gohome, runner: o.Runner, index: o.Index,
		log: o.Events, uploads: o.Uploads,
	}

	private := http.NewServeMux()
	private.HandleFunc("POST /api/logout", s.logout)
	private.HandleFunc("GET /api/events", s.events)
	s.routes(private)

	mux := http.NewServeMux()
	mux.Handle("/", static(o.Web))
	mux.HandleFunc("POST /api/login", s.login)
	mux.Handle("/api/", s.needLogin(s.once(private)))

	return s.checkHost(secureHeaders(http.NewCrossOriginProtection().Handler(mux)))
}

func (s *server) checkHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !slices.Contains(s.cfg.Hosts, config.CleanHost(r.Host)) {
			fail(w, http.StatusMisdirectedRequest, `This address is not in "hosts" in config.json.`)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func secureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// needLogin wants the cookie, and for every change also the key. Browsers send
// the cookie to all HTTPS ports of this host, so a server the agent started
// could get it. They keep the key for this port only.
func (s *server) needLogin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ok := false
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			ok = s.auth.Valid(s.token(r))
		} else {
			ok = s.auth.ValidKey(s.token(r), r.Header.Get("X-GoMii-Key"))
		}
		if !ok {
			fail(w, http.StatusUnauthorized, "Log in first.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// cookieName differs for plain HTTP: a browser that has the Secure cookie of
// the same host does not let plain HTTP replace it.
func (s *server) cookieName() string {
	if s.cfg.HTTPS() {
		return "gomii"
	}
	return "gomii-dev"
}

func (s *server) token(r *http.Request) string {
	c, err := r.Cookie(s.cookieName())
	if err != nil {
		return ""
	}
	return c.Value
}

func (s *server) setCookie(w http.ResponseWriter, value string, maxAge time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name: s.cookieName(), Value: value, Path: "/", MaxAge: int(maxAge.Seconds()),
		HttpOnly: true, SameSite: http.SameSiteStrictMode,
		Secure: s.cfg.HTTPS(), // browsers drop a Secure cookie on plain HTTP
	})
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Password string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
		fail(w, http.StatusBadRequest, "The request is not valid.")
		return
	}
	address, _, _ := net.SplitHostPort(r.RemoteAddr)
	value, key, err := s.auth.Login(address, in.Password)
	var wait *auth.TooManyError
	switch {
	case errors.As(err, &wait):
		seconds := strconv.Itoa(int(math.Ceil(wait.Wait.Seconds())))
		w.Header().Set("Retry-After", seconds)
		fail(w, http.StatusTooManyRequests, "Too many attempts. Try again in "+seconds+" s.")
	case errors.Is(err, auth.ErrWrongPassword):
		log.Printf("login failed from %s", address)
		fail(w, http.StatusUnauthorized, "Wrong password.")
	case err != nil:
		internal(w, err)
	default:
		s.setCookie(w, value, auth.LoginLifetime)
		reply(w, r, map[string]string{"key": key})
	}
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	if err := s.auth.Logout(s.token(r)); err != nil {
		internal(w, err)
		return
	}
	s.setCookie(w, "", -time.Second)
	w.WriteHeader(http.StatusNoContent)
}

func static(web fs.FS) http.Handler {
	files := http.FileServerFS(web)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := fs.Stat(web, "index.html"); err != nil {
			fail(w, http.StatusNotFound, "The web app is not in this binary. Build it with `make`.")
			return
		}
		// Vite puts a hash of the content in the names under assets.
		cache := "no-cache"
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			cache = "public, max-age=31536000, immutable"
		}
		w.Header().Set("Cache-Control", cache)
		files.ServeHTTP(w, r)
	})
}

// reply sends JSON. A long session has megabytes of text, so it is compressed.
func reply(w http.ResponseWriter, r *http.Request, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		internal(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if len(data) < 4096 || !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		w.Write(data)
		return
	}
	w.Header().Set("Content-Encoding", "gzip")
	z, _ := gzip.NewWriterLevel(w, gzip.BestSpeed)
	z.Write(data)
	z.Close()
}

// fail sends a text the web app can show as it is.
func fail(w http.ResponseWriter, code int, text string) { http.Error(w, text, code) }

func internal(w http.ResponseWriter, err error) {
	log.Print(err)
	fail(w, http.StatusInternalServerError, "GoMii has a problem. Its log says more.")
}
