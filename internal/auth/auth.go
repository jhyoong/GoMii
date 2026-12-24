// Package auth holds the password and the logins. The file has only hashes,
// because the agent's own shell can read it.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"
	"sync"
	"syscall"
	"time"

	"golang.org/x/crypto/argon2"
)

const (
	LoginLifetime = 30 * 24 * time.Hour
	minPassword   = 12
	freeAttempts  = 3
	maxWait       = 30 * time.Second
	forgetAfter   = 10 * time.Minute
)

var ErrWrongPassword = errors.New("wrong password")

// TooManyError says how long to wait before the next login attempt.
type TooManyError struct{ Wait time.Duration }

func (e *TooManyError) Error() string {
	return fmt.Sprintf("too many attempts, wait %s", e.Wait.Round(time.Second))
}

type passwordHash struct {
	Salt    []byte `json:"salt"`
	Hash    []byte `json:"hash"`
	Time    uint32 `json:"time"`
	Memory  uint32 `json:"memory"` // KiB
	Threads uint8  `json:"threads"`
}

func (p *passwordHash) of(password string) []byte {
	return argon2.IDKey([]byte(password), p.Salt, p.Time, p.Memory, p.Threads, 32)
}

type login struct {
	Hash    []byte    `json:"hash"`
	KeyHash []byte    `json:"keyHash"`
	Expires time.Time `json:"expires"`
}

type file struct {
	Password *passwordHash `json:"password"`
	Logins   []login       `json:"logins"`
}

// Store reads its file on every call, so `gomii passwd` takes effect in a
// running server at once.
type Store struct {
	path string

	attemptMu sync.Mutex         // one attempt at a time
	failures  map[string]failure // by client address, so one device cannot lock out another
}

type failure struct {
	count   int
	nextTry time.Time
}

func Open(path string) *Store { return &Store{path: path, failures: map[string]failure{}} }

// lock keeps other writers out, also those in another process.
func (s *Store) lock() (unlock func(), err error) {
	f, err := os.OpenFile(s.path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
		if err != syscall.EINTR {
			break
		}
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return func() { f.Close() }, nil
}

func (s *Store) read() (f file, err error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return f, nil
	}
	if err != nil {
		return f, err
	}
	if err := json.Unmarshal(data, &f); err != nil {
		return f, fmt.Errorf("%s: %w", s.path, err)
	}
	return f, nil
}

func (s *Store) write(f file) error {
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *Store) HasPassword() (bool, error) {
	f, err := s.read()
	return f.Password != nil, err
}

// SetPassword replaces the password and ends all logins.
func (s *Store) SetPassword(password string) error {
	if len(password) < minPassword {
		return fmt.Errorf("the password needs at least %d characters", minPassword)
	}
	p := &passwordHash{Salt: make([]byte, 16), Time: 3, Memory: 64 * 1024, Threads: 4}
	rand.Read(p.Salt)
	p.Hash = p.of(password)
	unlock, err := s.lock()
	if err != nil {
		return err
	}
	defer unlock()
	return s.write(file{Password: p})
}

// Login checks the password sent from a client address and returns the value for the
// cookie, and the key that each change must carry too.
func (s *Store) Login(address, password string) (token, key string, err error) {
	s.attemptMu.Lock()
	defer s.attemptMu.Unlock()
	maps.DeleteFunc(s.failures, func(_ string, f failure) bool { return time.Since(f.nextTry) > forgetAfter })
	failed := s.failures[address]
	if wait := time.Until(failed.nextTry); wait > 0 {
		return "", "", &TooManyError{wait}
	}
	f, err := s.read()
	if err != nil {
		return "", "", err
	}
	if f.Password == nil {
		return "", "", errors.New("no password is set: run `gomii passwd`")
	}
	if subtle.ConstantTimeCompare(f.Password.of(password), f.Password.Hash) != 1 {
		failed.count++
		failed.nextTry = time.Now().Add(waitAfter(failed.count))
		s.failures[address] = failed
		return "", "", ErrWrongPassword
	}
	delete(s.failures, address)
	return s.addLogin(f.Password)
}

func (s *Store) addLogin(checked *passwordHash) (token, key string, err error) {
	unlock, err := s.lock()
	if err != nil {
		return "", "", err
	}
	defer unlock()
	f, err := s.read()
	if err != nil {
		return "", "", err
	}
	if f.Password == nil || !slices.Equal(f.Password.Hash, checked.Hash) {
		return "", "", ErrWrongPassword // changed since the check
	}
	token, key = rand.Text(), rand.Text()
	now := time.Now()
	f.Logins = slices.DeleteFunc(f.Logins, func(l login) bool { return now.After(l.Expires) })
	f.Logins = append(f.Logins, login{Hash: hashToken(token), KeyHash: hashToken(key), Expires: now.Add(LoginLifetime)})
	return token, key, s.write(f)
}

// Valid reports whether the cookie value belongs to a login.
func (s *Store) Valid(token string) bool {
	_, ok := s.find(token)
	return ok
}

// ValidKey reports whether key was given out together with this cookie value.
func (s *Store) ValidKey(token, key string) bool {
	l, ok := s.find(token)
	return ok && subtle.ConstantTimeCompare(l.KeyHash, hashToken(key)) == 1
}

func (s *Store) find(token string) (login, bool) {
	f, err := s.read()
	if err != nil {
		return login{}, false
	}
	hash, now := hashToken(token), time.Now()
	i := slices.IndexFunc(f.Logins, func(l login) bool {
		return subtle.ConstantTimeCompare(l.Hash, hash) == 1 && now.Before(l.Expires)
	})
	if i < 0 {
		return login{}, false
	}
	return f.Logins[i], true
}

func (s *Store) Logout(token string) error {
	unlock, err := s.lock()
	if err != nil {
		return err
	}
	defer unlock()
	f, err := s.read()
	if err != nil {
		return err
	}
	hash := hashToken(token)
	f.Logins = slices.DeleteFunc(f.Logins, func(l login) bool { return slices.Equal(l.Hash, hash) })
	return s.write(f)
}

func hashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

func waitAfter(failed int) time.Duration {
	if failed < freeAttempts {
		return 0
	}
	if n := failed - freeAttempts; n < 5 {
		return time.Second << n
	}
	return maxWait
}
