package familiar

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

type Store struct {
	mu       sync.Mutex
	path     string
	lock     *os.File
	data     Durable
	poisoned error
	write    func(string, []byte) error
}

func Open(dir string) (*Store, error) {
	if e := os.MkdirAll(dir, 0700); e != nil {
		return nil, e
	}
	l, e := lockFile(filepath.Join(dir, "runtime.lock"))
	if e != nil {
		return nil, fmt.Errorf("host directory already in use or unavailable: %w", e)
	}
	s := &Store{path: filepath.Join(dir, "host.json"), lock: l}
	ok := false
	defer func() {
		if !ok {
			l.Close()
		}
	}()
	b, e := os.ReadFile(s.path)
	if errors.Is(e, os.ErrNotExist) {
		_, key, e := ed25519.GenerateKey(rand.Reader)
		if e != nil {
			return nil, e
		}
		name, board := initialIdentityFields()
		s.data = Durable{Edition: 2, Version: Protocol, PrivateKey: hex.EncodeToString(key), RealmKey: id() + id(), Token: id() + id(), Config: initialHostConfig(name, board, runtime.GOOS),
			Peers: map[string]Peer{}, Residents: map[string]Familiar{}, Out: map[string]Outbox{}, Staged: map[string]Transfer{}, Receipts: map[string]Receipt{}, Seen: map[string]uint64{}, Reservations: map[string]string{}}
		if e = s.persist(&s.data); e != nil {
			return nil, e
		}
	} else if e != nil {
		return nil, e
	} else if e = json.Unmarshal(b, &s.data); e != nil {
		return nil, e
	}
	if s.data.PendingIdentity != nil {
		if !s.data.BackupHold || !freshForRestore(&s.data) || !validStore(*s.data.PendingIdentity) || s.data.PendingIdentity.PendingIdentity != nil || retirementSafe(s.data.PendingIdentity) != nil {
			return nil, errors.New("invalid staged identity restore")
		}
		next := *s.data.PendingIdentity
		if e = s.persist(&next); e != nil {
			return nil, e
		}
		s.data = next
	}
	if !validStore(s.data) {
		return nil, errors.New("invalid or unsupported host state")
	}
	if s.data.Edition > 2 {
		return nil, errors.New("this host file needs a newer application")
	}
	if s.data.Edition < 2 {
		backup := filepath.Join(dir, "host.pre-v020.json")
		if _, err := os.Stat(backup); errors.Is(err, os.ErrNotExist) {
			if err = atomicWrite(backup, b); err != nil {
				return nil, fmt.Errorf("private upgrade backup: %w", err)
			}
		} else if err != nil {
			return nil, err
		}
		s.data.Edition = 2
		if e = s.persist(&s.data); e != nil {
			return nil, e
		}
	}
	if !s.data.UpdateLocked && migrateHouseStorage(&s.data) {
		if e = s.persist(&s.data); e != nil {
			return nil, fmt.Errorf("save house storage migration: %w", e)
		}
	}
	ok = true
	return s, nil
}
func validStore(d Durable) bool {
	return d.Version == Protocol && validIdentityKey(d.PrivateKey) && len(d.RealmKey) == 64 && len(d.Token) == 64 && d.Residents != nil && d.Out != nil && d.Receipts != nil && d.Staged != nil && d.Peers != nil && d.Reservations != nil && d.Seen != nil
}
func (s *Store) Close() error { return s.lock.Close() }
func (s *Store) persist(d *Durable) error {
	b, e := json.Marshal(d)
	if e != nil {
		return persistenceStage("encode state", e)
	}
	if s.write != nil {
		return s.write(s.path, b)
	}
	return atomicWrite(s.path, b)
}

type retryablePersistence struct{ error }

func (e retryablePersistence) Unwrap() error { return e.error }

func persistenceStage(stage string, err error) error {
	// os.PathError and os.LinkError include the user's state directory.
	var retryable retryablePersistence
	if errors.As(err, &retryable) {
		return retryablePersistence{persistenceStage(stage, retryable.error)}
	}
	var path *os.PathError
	var link *os.LinkError
	switch {
	case errors.As(err, &path):
		err = path.Err
	case errors.As(err, &link):
		err = link.Err
	}
	return fmt.Errorf("%s: %w", stage, err)
}

func retryPersistence(operation func() error, transient func(error) bool, retryable func(error) bool, sleep func(time.Duration)) error {
	delays := [...]time.Duration{20, 40, 80, 160, 320}
	var err error
	for i := 0; ; i++ {
		err = operation()
		if err == nil || !transient(err) || i == len(delays) {
			break
		}
		sleep(delays[i] * time.Millisecond)
	}
	if err != nil && retryable(err) {
		return retryablePersistence{err}
	}
	return err
}

func atomicWrite(path string, b []byte) error {
	var f *os.File
	e := retryStateWrite(func() error {
		var err error
		f, err = os.CreateTemp(filepath.Dir(path), ".writing-*")
		return err
	})
	if e != nil {
		return persistenceStage("create temporary state file", e)
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(b); e != nil {
		f.Close()
		return persistenceStage("write temporary state file", e)
	}
	if e = f.Sync(); e != nil {
		f.Close()
		return persistenceStage("flush temporary state file", e)
	}
	if e = f.Close(); e != nil {
		return persistenceStage("close temporary state file", e)
	}
	if e = durableReplace(f.Name(), path); e != nil {
		return persistenceStage("replace state file", e)
	}
	return nil
}
func copyState[T any](v T) T {
	b, e := json.Marshal(v)
	if e != nil {
		panic(e)
	}
	var out T
	if e = json.Unmarshal(b, &out); e != nil {
		panic(e)
	}
	return out
}
func (s *Store) update(fn func(*Durable) error) error { return s.change(fn, false) }
func (s *Store) change(fn func(*Durable) error, upgrade bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.poisoned != nil {
		return s.poisoned
	}
	if s.data.UpdateLocked && !upgrade {
		return errors.New("host update in progress; state is frozen")
	}
	next := copyState(s.data)
	if e := fn(&next); e != nil {
		return e
	}
	if e := s.persist(&next); e != nil {
		var retryable retryablePersistence
		if errors.As(e, &retryable) {
			return fmt.Errorf("state replacement rejected; check storage or retry: %w", e)
		}
		s.poisoned = fmt.Errorf("persistence failed; restart after checking storage: %w", e)
		return s.poisoned
	}
	s.data = next
	return nil
}
func (s *Store) view(fn func(*Durable)) { s.mu.Lock(); defer s.mu.Unlock(); fn(&s.data) }
func realm(s *Durable) string           { return digest([]byte(s.RealmKey)) }

func (s *Store) persistenceFailure() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.poisoned == nil {
		return ""
	}
	return s.poisoned.Error()
}
