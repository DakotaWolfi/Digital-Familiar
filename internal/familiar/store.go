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
)

type Store struct {
	mu       sync.Mutex
	path     string
	lock     *os.File
	data     Durable
	poisoned error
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
		return e
	}
	return atomicWrite(s.path, b)
}
func atomicWrite(path string, b []byte) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".writing-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(b); e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return durableReplace(f.Name(), path)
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
		s.poisoned = fmt.Errorf("persistence failed; restart after checking storage: %w", e)
		return s.poisoned
	}
	s.data = next
	return nil
}
func (s *Store) view(fn func(*Durable)) { s.mu.Lock(); defer s.mu.Unlock(); fn(&s.data) }
func realm(s *Durable) string           { return digest([]byte(s.RealmKey)) }
