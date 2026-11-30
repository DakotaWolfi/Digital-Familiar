package familiar

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"
)

const backupLabel = "digital-familiar:identity-backup:1"

type identityArchive struct {
	Format            string
	Salt, Nonce, Data []byte
}

type backupCheckpoint struct {
	State   Durable
	Address string
}

func backupCipher(password string, salt []byte) (cipher.AEAD, error) {
	if len(password) < 12 || len(password) > 256 || len(salt) != 16 {
		return nil, errors.New("use a backup password of 12 to 256 bytes")
	}
	key, e := pbkdf2.Key(sha256.New, password, salt, 600000, 32)
	if e != nil {
		return nil, e
	}
	block, e := aes.NewCipher(key)
	clear(key)
	if e != nil {
		return nil, e
	}
	return cipher.NewGCM(block)
}

func backupIdentity(h *Host, password string) (identityArchive, error) {
	var checkpoint backupCheckpoint
	var err error
	h.DB.view(func(d *Durable) {
		err = retirementSafe(d)
		if err == nil && (d.Retirement != nil || d.BackupHold) {
			err = errors.New("identity is retired or pending activation")
		}
		if err == nil {
			checkpoint = backupCheckpoint{State: copyState(*d), Address: h.card(d).Address}
		}
	})
	if err != nil {
		return identityArchive{}, err
	}
	if h.routes.contact(h.ID).Conflict {
		return identityArchive{}, errors.New("resolve copied host identity first")
	}
	checkpoint.State.InviteCode, checkpoint.State.InvitePeer, checkpoint.State.InviteUntil = "", "", 0
	checkpoint.State.UpdateExpected, checkpoint.State.UpdateOriginal, checkpoint.State.UpdateHost = "", "", ""
	checkpoint.State.UpdateResidents = nil
	checkpoint.State.UpdateLocked, checkpoint.State.UpdateWasDraining = false, false
	plain, err := json.Marshal(checkpoint)
	if err != nil || len(plain) > 2*MiB {
		return identityArchive{}, errors.New("identity backup exceeds the import limit")
	}
	a := identityArchive{Format: backupLabel, Salt: make([]byte, 16)}
	if _, err = rand.Read(a.Salt); err != nil {
		return identityArchive{}, err
	}
	gcm, err := backupCipher(password, a.Salt)
	if err != nil {
		return identityArchive{}, err
	}
	a.Nonce = make([]byte, gcm.NonceSize())
	if _, err = rand.Read(a.Nonce); err != nil {
		return identityArchive{}, err
	}
	a.Data = gcm.Seal(nil, a.Nonce, plain, []byte(backupLabel))
	clear(plain)
	return a, nil
}

func openIdentityArchive(archive, password string) (backupCheckpoint, error) {
	var p backupCheckpoint
	var a identityArchive
	if len(archive) > 3*MiB || json.Unmarshal([]byte(archive), &a) != nil || a.Format != backupLabel {
		return p, errors.New("invalid identity backup format")
	}
	gcm, e := backupCipher(password, a.Salt)
	if e != nil {
		return p, e
	}
	if len(a.Nonce) != gcm.NonceSize() {
		return p, errors.New("invalid identity backup nonce")
	}
	plain, e := gcm.Open(nil, a.Nonce, a.Data, []byte(backupLabel))
	if e != nil {
		return p, errors.New("incorrect backup password or damaged backup")
	}
	defer clear(plain)
	if json.Unmarshal(plain, &p) != nil || !validStore(p.State) || p.State.Version != Protocol || p.State.Edition != 2 || p.State.BackupHold || p.State.UpdateLocked || p.State.Retirement != nil || retirementSafe(&p.State) != nil {
		return p, errors.New("backup is not an eligible empty-host checkpoint")
	}
	return p, nil
}

func (h *Host) restoreIdentity(c Command) error {
	if c.Value != "restore empty host" {
		return errors.New("confirm restoration into a fresh empty installation")
	}
	p, e := openIdentityArchive(c.Text, c.Reason)
	if e != nil {
		return e
	}
	return h.DB.update(func(d *Durable) error {
		if !freshForRestore(d) || d.BackupHold || d.Retirement != nil {
			return errors.New("restore requires a fresh empty installation")
		}
		// The checkpoint is installed on next startup under the store lock. A fresh
		// process may no longer receive a familiar while the checkpoint is queued.
		p.State.Token = d.Token
		p.State.BackupHold = true
		p.State.RestoreFrom = p.Address
		d.PendingIdentity = &p.State
		d.BackupHold = true
		return nil
	})
}

func freshForRestore(d *Durable) bool {
	return len(d.Projects)+len(d.Objects)+len(d.Seen)+len(d.Peers)+len(d.Revoked)+len(d.Receipts)+len(d.Reservations)+len(d.Residents)+len(d.Out)+len(d.Staged) == 0
}

func (h *Host) activateRestored(ctx context.Context, confirm string) error {
	if confirm != "activate "+h.ID {
		return errors.New("confirm the original installation has stopped")
	}
	var address string
	var held, pending bool
	h.DB.view(func(d *Durable) { address, held, pending = d.RestoreFrom, d.BackupHold, d.PendingIdentity != nil })
	if pending {
		return errors.New("restart the host to apply the staged backup")
	}
	if !held && !h.routes.contact(h.ID).Conflict {
		return errors.New("identity is already active")
	}
	var candidates []string
	if validAddress(address) == nil {
		candidates = append(candidates, address)
	}
	if c := h.routes.contact(h.ID); validAddress(c.InstanceAddress) == nil && !contains(candidates, c.InstanceAddress) {
		candidates = append(candidates, c.InstanceAddress)
	}
	verified := 0
	for _, peer := range h.peers() {
		var s Summary
		q, stop := context.WithTimeout(ctx, 2*time.Second)
		_, e := h.direct(q, peer, "status", nil, &s)
		stop()
		if e != nil || s.Identity.Instance == "" || s.Host.ID != peer.ID {
			continue
		}
		verified++
		for _, r := range s.HostRevocations {
			if r.ID == h.ID {
				return errors.New("this identity was retired by its former installation")
			}
		}
		for _, known := range s.Peers {
			if known.ID == h.ID && validAddress(known.Address) == nil && !contains(candidates, known.Address) {
				candidates = append(candidates, known.Address)
			}
		}
	}
	if len(h.peers()) > 0 && verified == 0 {
		return errors.New("bring a paired v0.4.6 host online to check for an active older copy")
	}
	for _, addr := range candidates {
		if addr == h.addr {
			continue
		}
		var instance string
		q, stop := context.WithTimeout(ctx, time.Second)
		_, e := h.direct(q, Peer{ID: h.ID, Address: addr}, "host-instance", nil, &instance)
		stop()
		if e == nil && instance != h.instance {
			return errors.New("the original installation is still active")
		}
	}
	if e := h.DB.update(func(d *Durable) error { d.BackupHold = false; d.RestoreFrom = ""; return nil }); e != nil {
		return e
	}
	h.routes.change(h.ID, func(c *peerContact) { c.Conflict = false; c.InstanceAddress = "" })
	return nil
}

func validIdentityKey(raw string) bool {
	b, e := hex.DecodeString(raw)
	return e == nil && len(b) == ed25519.PrivateKeySize && secureEqual(raw, hex.EncodeToString(ed25519.NewKeyFromSeed(b[:ed25519.SeedSize])))
}
