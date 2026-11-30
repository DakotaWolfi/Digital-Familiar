package familiar

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

const paletteKey = "digital-familiar/palette/1"

type Palette [7]string

func PaletteOf(f Familiar) (p Palette) {
	v := f.Preferences[paletteKey]
	if len(v) != len(p) {
		return p
	}
	copy(p[:], v)
	return p
}

func nameFor(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" || !utf8.ValidString(s) || len(s) > 96 {
		return "", errors.New("enter a name between 1 and 96 UTF-8 bytes")
	}
	for _, r := range s {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
			return "", errors.New("names cannot contain line breaks, invisible formatting or control characters")
		}
	}
	return s, nil
}

func (h *Host) customise(c Command) error {
	return h.withFamiliar(c.ID, func(f *Familiar) error {
		switch c.Action {
		case "rename":
			s, e := nameFor(c.Name)
			if e != nil {
				return e
			}
			f.Name = s
		case "palette":
			if c.Text != "" {
				if e := saveCollar(f, c.Text); e != nil {
					return e
				}
			}
			if len(c.Hosts) == 0 {
				delete(f.Preferences, paletteKey)
				return nil
			}
			var p Palette
			if len(c.Hosts) != len(p) {
				return errors.New("seven sprite colours are required")
			}
			for i, s := range c.Hosts {
				if len(s) != 7 || s[0] != '#' {
					return errors.New("colours must use #RRGGBB")
				}
				if _, e := hex.DecodeString(s[1:]); e != nil {
					return errors.New("colours must use #RRGGBB")
				}
				p[i] = strings.ToLower(s)
			}
			f.Preferences[paletteKey] = p[:]
		}
		return nil
	})
}

// Retain no name or private memories in a deletion marker. The permanent
// device key and existing household authentication bind it to this household.
type Deletion struct {
	ID, Authority, Owner, Key, Proof string
	Epoch                            uint64
}

func (d Deletion) data() []byte {
	d.Proof = ""
	b, _ := json.Marshal(d)
	return b
}
func pendingFor(d *Durable, fid string) bool {
	if globalClaimed(d, fid) {
		return true
	}
	for _, t := range d.Staged {
		if t.Familiar.ID == fid {
			return true
		}
	}
	for _, o := range d.Out {
		if o.Transfer.Familiar.ID == fid && o.Phase != "cancelled" {
			return true
		}
	}
	for _, r := range d.Receipts {
		if r.Familiar == fid && !r.Finalized && (r.Phase == "sent" || r.Phase == "committed") {
			return true
		}
	}
	return false
}
func forget(d *Durable, m Deletion) {
	if d.Deletions == nil {
		d.Deletions = map[string]Deletion{}
	}
	d.Deletions[m.ID] = m
	interruptWork(d, m.ID)
	delete(d.Positions, m.ID)
	leaveHouse(d, m.ID)
	delete(d.HouseExits, m.ID)
	delete(d.Residents, m.ID)
	delete(d.Reservations, m.ID)
	delete(d.Trips, m.ID)
	delete(d.Config.ResidentLimits, m.ID)
	if d.Config.Desktop != nil {
		delete(d.Config.Desktop.Residents, m.ID)
	}
	for tx, t := range d.Staged {
		if t.Familiar.ID == m.ID {
			delete(d.Staged, tx)
			r := d.Receipts[tx]
			r.Phase = "aborted"
			r.Finalized = true
			d.Receipts[tx] = r
		}
	}
	for tx, t := range d.Out {
		if t.Transfer.Familiar.ID == m.ID {
			delete(d.Out, tx)
		}
	}
	for tx, r := range d.Receipts {
		if r.Familiar == m.ID && !r.Finalized {
			r.Finalized = true
			d.Receipts[tx] = r
		}
	}
	d.Seen[m.ID] = max(d.Seen[m.ID], m.Epoch)
}
func (h *Host) deleteResident(ctx context.Context, c Command) (any, error) {
	if _, busy := h.activeJobs.LoadOrStore(c.ID, true); busy {
		return nil, errors.New("an owner operation or handover is in progress")
	}
	defer h.activeJobs.Delete(c.ID)
	var marker Deletion
	var backedUp bool
	err := h.DB.update(func(d *Durable) error {
		if pendingFor(d, c.ID) {
			return errors.New("settle the unresolved handover before deleting")
		}
		f, ok := d.Residents[c.ID]
		if !ok {
			return errAbsent
		}
		if c.Value != "delete" || c.Name != f.Name {
			return errors.New("confirm deletion by typing the current familiar name exactly")
		}
		if c.Reserve {
			dir := filepath.Join(h.Dir, "deleted-backups")
			if e := os.MkdirAll(dir, 0700); e != nil {
				return e
			}
			b, e := json.MarshalIndent(f, "", "  ")
			if e != nil {
				return e
			}
			if e = atomicWrite(filepath.Join(dir, f.ID+".json"), b); e != nil {
				return e
			}
			backedUp = true
		}
		key, _ := hex.DecodeString(d.PrivateKey)
		pub := ed25519.PrivateKey(key).Public().(ed25519.PublicKey)
		marker = Deletion{ID: f.ID, Authority: h.ID, Owner: f.Owner, Epoch: f.Epoch, Key: hex.EncodeToString(pub)}
		marker.Proof = hex.EncodeToString(ed25519.Sign(key, marker.data()))
		forget(d, marker)
		return nil
	})
	if err != nil {
		return nil, err
	}
	// Release reservations on reachable v0.2.0 hosts too. An offline updated
	// host applies the signed marker during its next authenticated discovery.
	for _, p := range h.peers() {
		if e := h.call(ctx, p, "deleted", marker, nil); e != nil && strings.Contains(e.Error(), "unsupported protocol operation") {
			_ = h.call(ctx, p, "unreserve", marker.ID, nil)
		}
		if ctx.Err() != nil {
			break
		}
	}
	return map[string]bool{"Backup": backedUp}, nil
}
func (h *Host) learnDeletions(markers []Deletion) error {
	if len(markers) == 0 {
		return nil
	}
	var key string
	valid := make([]Deletion, 0, len(markers))
	h.DB.view(func(d *Durable) {
		key = realm(d)
		for _, m := range markers {
			if d.Deletions[m.ID].Epoch < m.Epoch && m.Owner == key {
				valid = append(valid, m)
			}
		}
	})
	markers = valid[:0]
	for _, m := range valid {
		pub, e := hex.DecodeString(m.Key)
		proof, pe := hex.DecodeString(m.Proof)
		fid, ie := hex.DecodeString(m.ID)
		if e == nil && pe == nil && ie == nil && len(fid) == 16 && len(pub) == ed25519.PublicKeySize && digest(pub) == m.Authority && ed25519.Verify(pub, m.data(), proof) {
			markers = append(markers, m)
		}
	}
	if len(markers) == 0 {
		return nil
	}
	return h.DB.update(func(d *Durable) error {
		if realm(d) != key {
			return nil
		}
		for _, m := range markers {
			if d.Deletions[m.ID].Epoch >= m.Epoch || d.Seen[m.ID] > m.Epoch {
				continue
			}
			forget(d, m)
		}
		return nil
	})
}
