// Command gomii serves gohome sessions to a browser on your own network.
package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/jhyoong/GoMii/internal/api"
	"github.com/jhyoong/GoMii/internal/auth"
	"github.com/jhyoong/GoMii/internal/config"
	"github.com/jhyoong/GoMii/internal/gohome"
	"github.com/jhyoong/GoMii/internal/runner"
	"github.com/jhyoong/GoMii/web"
)

const eventLogBytes = 32 << 20

func main() {
	home, err := os.UserHomeDir()
	if err == nil {
		err = run(context.Background(), filepath.Join(home, ".gomii"), os.Args[1:], os.Stdin, os.Stdout)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "gomii:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, dir string, args []string, stdin io.Reader, stdout io.Writer) error {
	store := auth.Open(filepath.Join(dir, "auth.json"))
	switch {
	case len(args) == 0:
		return serve(ctx, dir, store)
	case len(args) == 1 && args[0] == "passwd":
		return passwd(dir, store, stdin, stdout)
	}
	return errors.New("usage: gomii          start the server\n              gomii passwd   set the password")
}

func passwd(dir string, store *auth.Store, stdin io.Reader, stdout io.Writer) error {
	password, err := readPassword(stdin, stdout)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := store.SetPassword(password); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "Password set. All devices must log in again.")
	return nil
}

// readPassword asks twice on a terminal. Otherwise it reads one line.
func readPassword(stdin io.Reader, stdout io.Writer) (string, error) {
	f, ok := stdin.(*os.File)
	if !ok || !term.IsTerminal(int(f.Fd())) {
		line, err := bufio.NewReader(stdin).ReadString('\n')
		if err != nil && err != io.EOF {
			return "", err
		}
		return strings.TrimRight(line, "\r\n"), nil
	}
	ask := func(prompt string) (string, error) {
		fmt.Fprint(stdout, prompt)
		b, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(stdout)
		return string(b), err
	}
	first, err := ask("New password: ")
	if err != nil {
		return "", err
	}
	second, err := ask("Again: ")
	if err != nil {
		return "", err
	}
	if first != second {
		return "", errors.New("the passwords are not the same")
	}
	return first, nil
}

func serve(ctx context.Context, dir string, store *auth.Store) error {
	cfg, err := config.Load(filepath.Join(dir, "config.json"))
	if err != nil {
		return err
	}
	if ok, err := store.HasPassword(); err != nil {
		return err
	} else if !ok {
		return errors.New("no password is set: run `gomii passwd` first")
	}

	program := gohome.Program{Path: cfg.Gohome}
	events := runner.NewLog(eventLogBytes)
	manager := runner.NewManager(program, events, time.Duration(cfg.IdleCloseMinutes)*time.Minute)
	defer manager.Close()

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv := &http.Server{
		Addr: cfg.Listen,
		Handler: api.New(api.Options{
			Config: cfg, Auth: store, Gohome: program, Runner: manager, Events: events,
			Index: runner.NewIndex(program, cfg.Projects), Uploads: filepath.Join(dir, "uploads"), Web: web.Dist(),
		}),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		// Event streams never end by themselves. This ends them at shutdown.
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	failed := make(chan error, 1)
	if cfg.HTTPS() {
		// Read the files for each connection, so a renewed certificate is
		// used without a restart.
		load := func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
			c, err := tls.LoadX509KeyPair(cfg.TLSCert, cfg.TLSKey)
			return &c, err
		}
		if _, err := load(nil); err != nil {
			return err
		}
		srv.TLSConfig = &tls.Config{GetCertificate: load}
		log.Printf("listening on https://%s", cfg.Listen)
		go func() { failed <- srv.ListenAndServeTLS("", "") }()
	} else {
		log.Printf("listening on http://%s. This is NOT encrypted: use it for development only", cfg.Listen)
		go func() { failed <- srv.ListenAndServe() }()
	}
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	wait, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return srv.Shutdown(wait)
}
