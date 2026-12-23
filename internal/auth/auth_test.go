package auth

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"
)

const (
	password = "correct horse battery"
	phone    = "192.168.1.5"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	s := Open(filepath.Join(t.TempDir(), "auth.json"))
	if err := s.SetPassword(password); err != nil {
		t.Fatal(err)
	}
	return s
}

func mustLogin(t *testing.T, s *Store) string {
	t.Helper()
	token, _, err := s.Login(phone, password)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func TestLogin(t *testing.T) {
	s := newStore(t)
	if _, _, err := s.Login(phone, "wrong"); !errors.Is(err, ErrWrongPassword) {
		t.Errorf("wrong password: %v", err)
	}
	token := mustLogin(t, s)
	if !s.Valid(token) {
		t.Error("new token is not valid")
	}
	if s.Valid("") || s.Valid(token+"x") {
		t.Error("an unknown token is valid")
	}
}

func TestKeyBelongsToItsLogin(t *testing.T) {
	s := newStore(t)
	token, key, err := s.Login(phone, password)
	if err != nil {
		t.Fatal(err)
	}
	other, otherKey, err := s.Login(phone, password)
	if err != nil {
		t.Fatal(err)
	}
	if !s.ValidKey(token, key) || !s.ValidKey(other, otherKey) {
		t.Error("a right key is refused")
	}
	for _, k := range []string{"", token, otherKey} {
		if s.ValidKey(token, k) {
			t.Errorf("key %q is accepted", k)
		}
	}
	if s.ValidKey("", key) {
		t.Error("the key works without the cookie")
	}
	if data, _ := os.ReadFile(s.path); bytes.Contains(data, []byte(key)) {
		t.Error("the file holds the key")
	}
}

func TestLoginSurvivesRestart(t *testing.T) {
	s := newStore(t)
	token := mustLogin(t, s)
	if !Open(s.path).Valid(token) {
		t.Error("token is lost after a restart")
	}
}

func TestFileHoldsNoSecret(t *testing.T) {
	s := newStore(t)
	token := mustLogin(t, s)
	data, err := os.ReadFile(s.path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte(token)) || bytes.Contains(data, []byte(password)) {
		t.Error("the file holds the token or the password")
	}
	info, err := os.Stat(s.path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", info.Mode())
	}
}

func TestLogoutEndsOnlyThatLogin(t *testing.T) {
	s := newStore(t)
	a, b := mustLogin(t, s), mustLogin(t, s)
	if err := s.Logout(a); err != nil {
		t.Fatal(err)
	}
	if s.Valid(a) || !s.Valid(b) {
		t.Errorf("a valid: %v, b valid: %v", s.Valid(a), s.Valid(b))
	}
}

// `gomii passwd` runs in another process than the server.
func TestNewPasswordEndsAllLogins(t *testing.T) {
	s := newStore(t)
	token := mustLogin(t, s)
	if err := Open(s.path).SetPassword("another long password"); err != nil {
		t.Fatal(err)
	}
	if s.Valid(token) {
		t.Error("old login still works")
	}
	if _, _, err := s.Login(phone, password); !errors.Is(err, ErrWrongPassword) {
		t.Errorf("old password: %v", err)
	}
}

func TestShortPasswordIsRefused(t *testing.T) {
	if err := newStore(t).SetPassword("short"); err == nil {
		t.Error("accepted")
	}
}

func TestNoPasswordSet(t *testing.T) {
	s := Open(filepath.Join(t.TempDir(), "auth.json"))
	if ok, err := s.HasPassword(); ok || err != nil {
		t.Errorf("HasPassword: %v, %v", ok, err)
	}
	if _, _, err := s.Login(phone, ""); err == nil {
		t.Error("logged in without a password")
	}
}

func TestLoginExpires(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newStore(t)
		token := mustLogin(t, s)
		time.Sleep(LoginLifetime - time.Minute)
		if !s.Valid(token) {
			t.Error("expired too early")
		}
		time.Sleep(2 * time.Minute)
		if s.Valid(token) {
			t.Error("did not expire")
		}
	})
}

func TestAttemptsAreSlowedDown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newStore(t)
		for range freeAttempts {
			if _, _, err := s.Login(phone, "wrong"); !errors.Is(err, ErrWrongPassword) {
				t.Fatal(err)
			}
		}
		var wait *TooManyError
		if _, _, err := s.Login(phone, password); !errors.As(err, &wait) {
			t.Fatalf("not slowed down: %v", err)
		}
		time.Sleep(wait.Wait)
		if _, _, err := s.Login(phone, "wrong"); !errors.Is(err, ErrWrongPassword) {
			t.Fatal(err)
		}
		first := wait.Wait
		if _, _, err := s.Login(phone, password); !errors.As(err, &wait) || wait.Wait <= first {
			t.Fatalf("the wait does not grow: %v", err)
		}
		time.Sleep(wait.Wait)
		mustLogin(t, s)
		if _, _, err := s.Login(phone, "wrong"); !errors.Is(err, ErrWrongPassword) {
			t.Fatal("a good login did not reset the count")
		}
		mustLogin(t, s)
	})
}

func TestOneAddressCannotLockOutAnother(t *testing.T) {
	s := newStore(t)
	for range freeAttempts + 1 {
		s.Login("127.0.0.1", "wrong")
	}
	mustLogin(t, s)
}

func TestOldFailuresAreForgotten(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newStore(t)
		s.Login("10.0.0.1", "wrong")
		time.Sleep(forgetAfter + time.Second)
		s.Login(phone, "wrong")
		if len(s.failures) != 1 {
			t.Errorf("%d addresses are kept", len(s.failures))
		}
	})
}

// `gomii passwd` must not be undone by a server that is writing a login.
func TestPasswordChangeDuringLogins(t *testing.T) {
	server := newStore(t)
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			select {
			case <-stop:
				return
			default:
				if err := server.Logout("x"); err != nil {
					t.Error(err)
				}
			}
		}
	}()
	for i := range 20 {
		next := fmt.Sprintf("a long password %d", i)
		if err := Open(server.path).SetPassword(next); err != nil {
			t.Error(err)
		}
		if _, _, err := Open(server.path).Login(phone, next); err != nil {
			t.Errorf("the new password is not in force: %v", err)
		}
	}
	close(stop)
	<-stopped
}

func TestWaitHasALimit(t *testing.T) {
	if got := waitAfter(1000); got != maxWait {
		t.Errorf("waitAfter(1000) = %v", got)
	}
}
