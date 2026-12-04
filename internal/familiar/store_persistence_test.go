package familiar

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestPersistenceRetriesAndAtomicState(t *testing.T) {
	sharing, denied := errors.New("sharing violation"), errors.New("access denied")
	shared := func(e error) bool { return errors.Is(e, sharing) }
	waits, calls := 0, 0
	sleep := func(time.Duration) { waits++ }
	err := retryPersistence(func() error {
		calls++
		if calls < 3 {
			return sharing
		}
		return nil
	}, shared, shared, sleep)
	if err != nil || waits != 2 {
		t.Fatalf("retry did not recover: %v, %d waits", err, waits)
	}
	s, err := Open(t.TempDir())
	require(t, err)
	defer s.Close()
	assertName := func(name string) {
		s.view(func(d *Durable) {
			if d.Config.Name != name {
				t.Fatalf("expected %q, got %q", name, d.Config.Name)
			}
		})
	}
	before := s.data.Config.Name
	change := func(d *Durable) error { d.Config.Name = "changed"; return nil }
	s.write = func(string, []byte) error {
		err := retryPersistence(func() error { return sharing }, shared, shared, sleep)
		return persistenceStage("replace state file", err)
	}
	if err = s.update(change); !errors.Is(err, sharing) || s.poisoned != nil || waits != 7 {
		t.Fatalf("transient failure poisoned store or skipped bounded retries: %v", err)
	}
	assertName(before)
	s.write = nil
	require(t, s.update(change))
	assertName("changed")
	s.write = func(string, []byte) error {
		return persistenceStage("create temporary state file", &os.PathError{Op: "open", Path: "private-name", Err: denied})
	}
	err = s.update(func(d *Durable) error { d.Config.Name = "lost"; return nil })
	if !errors.Is(err, denied) || s.poisoned == nil || strings.Contains(err.Error(), "private-name") {
		t.Fatalf("permanent failure was hidden or exposed the state path: %v", err)
	}
	assertName("changed")
}
