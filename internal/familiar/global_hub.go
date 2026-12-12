package familiar

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	jitter "math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const globalHubVersion = 1
const globalHubLimit = 1900000

type hubLink struct {
	URL, Token, Household, Realm string
	Accepting, Automatic         bool
}

type guestAppearance struct {
	Name       string            `json:"name"`
	Species    string            `json:"species"`
	Appearance string            `json:"appearance"`
	Palette    map[string]string `json:"palette"`
	Collar     *Collar           `json:"collar,omitempty"`
}

type HubDestination struct {
	Host           string `json:"host"`
	Label          string `json:"label"`
	Household      string `json:"household"`
	HouseholdLabel string `json:"household_label"`
	Minutes        int    `json:"minutes"`
	Social         bool   `json:"social"`
}
type hubDirectory struct {
	Destinations []HubDestination `json:"destinations"`
	Homes        []string         `json:"homes"`
}

type HubTrip struct {
	Origin       string          `json:"origin_label,omitempty"`
	ID           string          `json:"id"`
	Familiar     string          `json:"familiar"`
	Source       string          `json:"source"`
	Home         string          `json:"home"`
	Destination  string          `json:"destination"`
	RetrieveAt   string          `json:"retrieve_at"`
	ClaimedBy    string          `json:"claimed_by"`
	State        string          `json:"state"`
	Appearance   guestAppearance `json:"appearance"`
	Epoch        uint64          `json:"epoch"`
	Revision     uint64          `json:"revision"`
	Serial       uint64          `json:"serial"`
	LastSync     int64           `json:"last_sync"`
	Now          int64           `json:"now"`
	Until        int64           `json:"until"`
	Lease        int64           `json:"lease"`
	Recall       bool            `json:"recall"`
	HomeOnline   bool            `json:"home_online"`
	Acknowledged bool            `json:"acknowledged"`
	Social       bool            `json:"social"`
	Souvenirs    bool            `json:"souvenirs"`
	Experiences  bool            `json:"experiences"`
}
type hubPoll struct {
	Owned  []HubTrip `json:"owned"`
	Offers []HubTrip `json:"offers"`
}

type hubDeparture struct {
	Familiar     Familiar
	Target       string
	Minutes      int
	Snapshot     string
	RecoveryHome string `json:",omitempty"`
}
type hubGuest struct {
	Epoch, Serial uint64
	Instance      string
	Stopping      bool
}
type hubReturn struct {
	Familiar Familiar
	Epoch    uint64
	Applied  bool
}
type hubState struct {
	Link        hubLink
	Out         map[string]hubDeparture               `json:",omitempty"`
	Visits      map[string]hubGuest                   `json:",omitempty"`
	Returns     map[string]hubReturn                  `json:",omitempty"`
	Hospitality *Hospitality                          `json:",omitempty"`
	Invites     map[string]map[string]string          `json:",omitempty"`
	Events      map[string]visitEvent                 `json:",omitempty"`
	Gifts       map[string]visitGift                  `json:",omitempty"`
	Cargo       map[string]map[string]visitExperience `json:",omitempty"`
	GuestOffers map[string]visitGift                  `json:",omitempty"`
}
type HubJournal struct{ ID, Name, Phase string }

type HubStatus struct {
	URL, Household, Failure string
	Accepting, Automatic    bool
	Connection              string
	LastContact, LastSync   int64
	StatusFresh, Syncing    bool
	Pending                 int
	Owned, Guests           []HubTrip
	Destinations            []HubDestination
	GuestActivities         map[string]string
	Journals                []HubJournal
	Admission               HubAdmission
	RetryAt, NextSyncAt     int64
	DirectoryChecked        bool
	DirectoryAt             int64
	DirectoryFresh          bool
	EnrolledHomes           []string
	Operations              map[string]HubOperationStatus
}
type HubOperationStatus struct {
	LastAttempt, LastSuccess int64
	Category, Message        string
	HTTP                     int
}
type HubAdmission struct {
	Accepting      bool
	Free, Visitors int
	Reason         string
	PublishedAt    int64
}
type hubCheckpoint struct {
	Trip, ID     string
	Familiar     Familiar
	RecoveryHome string `json:",omitempty"`
}
type hubOperationError struct {
	Code   int
	Reason string
}

func (e hubOperationError) Error() string {
	if e.Reason != "" {
		return fmt.Sprintf("Travel Hub HTTP %d: %s", e.Code, e.Reason)
	}
	return fmt.Sprintf("Travel Hub returned HTTP %d.", e.Code)
}

var hubEndpointClient = &http.Client{
	Timeout:       6 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// Only publish documented API codes, never arbitrary strings from the remote server.
func hubAPIReason(code string) string {
	switch code {
	case "active-trip-limit", "authentication-required", "checkpoint-locked", "custody-unavailable",
		"departure-cancelled", "destination-unavailable", "enroll-home-first", "familiar-already-travelling-or-stale",
		"guest-interaction-cooldown", "guest-interaction-disabled", "guest-social-disabled", "host-already-enrolled",
		"host-authentication-required", "host-limit", "household-already-bound", "hub-unavailable", "https-required", "compatible-host-required",
		"invalid-admission", "invalid-checkpoint", "invalid-gesture", "invalid-guest-event", "invalid-identifier",
		"invalid-json", "invalid-label", "invalid-number", "invalid-projection", "invalid-recovery-host", "json-required",
		"lease-fenced", "offer-unavailable", "owner-authentication-required", "pair-household-hosts-first",
		"post-required", "protocol-mismatch", "rate-limit", "recovery-hold", "registration-code-unavailable",
		"request-too-large", "schema-required", "setup-required", "stale-revision", "trip-conflict",
		"device-code-unavailable", "connections-schema-required", "unknown-operation", "unknown-trip", "duplicate-visit-item", "visit-journal-full", "guest-item-unavailable":
		return code
	default:
		return ""
	}
}

func hubIdentifier(s string, length int) bool {
	_, err := hex.DecodeString(s)
	return err == nil && len(s) == length && s == strings.ToLower(s)
}

func hubEndpoint(base string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(base))
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" ||
		u.ForceQuery || u.RawQuery != "" || u.Opaque != "" || len(base) > 400 {
		return "", errors.New("enter the travel portal HTTPS address")
	}
	return strings.TrimRight(u.String(), "/"), nil
}

type hubRateLimited struct{ until time.Time }

func (e hubRateLimited) Error() string {
	return "Travel Hub is rate limited (HTTP 429). Try again after " + e.until.Local().Format(time.TimeOnly) + "."
}

func hubRetryAfter(header string, current time.Time) time.Duration {
	if seconds, err := strconv.ParseInt(strings.TrimSpace(header), 10, 64); err == nil && seconds >= 0 {
		return time.Duration(min(86400, max(1, seconds))) * time.Second
	}
	if at, err := http.ParseTime(header); err == nil {
		return min(24*time.Hour, max(time.Second, at.Sub(current)))
	}
	return 15 * time.Second
}

func (h *Host) limitHub(header string) error {
	current := time.Now()
	retry := current.Add(hubRetryAfter(header, current) + jitter.N(time.Second))
	h.globalRetryUntil.Store(retry.UnixNano())
	return hubRateLimited{retry}
}

type hubBusyError struct{}

func (hubBusyError) Error() string { return "travel hub communication in progress; retry shortly" }

type hubConnectionError struct{ HubConnection }

func (e hubConnectionError) Error() string { return e.Message }

func hubResponseError(category, message string) error {
	return hubConnectionError{HubConnection{Category: category, Message: message}}
}

func hubProblem(err error) HubConnection {
	var connection hubConnectionError
	var rate hubRateLimited
	var operation hubOperationError
	switch {
	case errors.As(err, &connection):
		return connection.HubConnection
	case errors.As(err, &rate):
		return HubConnection{Category: "rate-limit", Message: rate.Error(), HTTP: http.StatusTooManyRequests}
	case errors.As(err, &operation):
		category, message := "request-rejected", operation.Error()
		switch {
		case operation.Code == http.StatusUnauthorized || contains([]string{"host-authentication-required", "owner-authentication-required", "authentication-required"}, operation.Reason):
			category, message = "authentication", operation.Error()+" Check the enrollment with the household owner."
		case operation.Code >= 500:
			category, message = "api-unavailable", operation.Error()+" The hub will be checked again automatically."
		case operation.Code == http.StatusConflict:
			category = "conflict"
		case operation.Reason == "protocol-mismatch":
			category, message = "protocol", operation.Error()+" Check the runtime and portal versions."
		case operation.Code >= 300 && operation.Code < 400:
			category, message = "redirect", operation.Error()+" Enter the final HTTPS portal address."
		case operation.Code == http.StatusForbidden && operation.Reason == "":
			category, message = "access-denied", operation.Error()+" Check the portal address and access with the household owner."
		case operation.Reason == "":
			category, message = "api", operation.Error()+" Check the HTTPS portal address and try the connection test."
		}
		return HubConnection{Category: category, Message: message, HTTP: operation.Code}
	default:
		return HubConnection{Category: "reconciliation", Message: "Travel reconciliation needs attention. Check the operation details and local journals."}
	}
}

func (h *Host) hubPost(ctx context.Context, link hubLink, token, operation string, values map[string]any, out any) (err error) {
	if link.URL == "" || !hubIdentifier(token, 64) {
		return errors.New("enroll this host in the travel hub")
	}
	if retry := time.Unix(0, h.globalRetryUntil.Load()); time.Now().Before(retry) {
		return hubRateLimited{retry}
	}
	start := time.Now()
	defer func() { h.recordHubOperation(operation, start, err) }()
	payload := map[string]any{"v": globalHubVersion, "op": operation}
	for k, v := range values {
		payload[k] = v
	}
	data, err := json.Marshal(payload)
	if err != nil || len(data) > globalHubLimit {
		return errors.New("travel checkpoint exceeds the hub limit")
	}
	req, err := http.NewRequestWithContext(ctx, "POST", link.URL+"/api.php", bytes.NewReader(data))
	if err != nil {
		return errors.New("invalid travel portal address")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	res, err := h.hubClient().Do(req)
	if err != nil {
		return hubConnectionError{hubNetworkError(err)}
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusTooManyRequests {
		return h.limitHub(res.Header.Get("Retry-After"))
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, globalHubLimit+1))
	var reply struct {
		Version int             `json:"v"`
		Data    json.RawMessage `json:"data"`
		Error   string          `json:"error"`
	}
	valid := err == nil && len(raw) <= globalHubLimit && json.Unmarshal(raw, &reply) == nil && reply.Version == globalHubVersion
	if res.StatusCode != http.StatusOK {
		reason := ""
		if valid {
			reason = hubAPIReason(reply.Error)
		}
		// Older portal installs could return their documented rate-limit
		// error in a conflict response. Other conflicts are custody errors.
		if res.StatusCode == http.StatusConflict && reason == "rate-limit" {
			return h.limitHub(res.Header.Get("Retry-After"))
		}
		if reason != "" || res.StatusCode == http.StatusConflict {
			return hubOperationError{res.StatusCode, reason}
		}
		return hubConnectionError{hubProblem(hubOperationError{Code: res.StatusCode})}
	}
	if !valid {
		if err != nil {
			problem := hubNetworkError(err)
			problem.HTTP = res.StatusCode
			return hubConnectionError{problem}
		}
		if reply.Version != 0 && reply.Version != globalHubVersion {
			return hubResponseError("protocol", "Travel Hub API protocol is incompatible with this app.")
		}
		return hubResponseError("api", "HTTPS works. The server did not return a valid Travel Hub API response.")
	}
	if len(reply.Data) == 0 || bytes.Equal(reply.Data, []byte("null")) || reply.Error != "" ||
		out != nil && json.Unmarshal(reply.Data, out) != nil {
		return hubResponseError("api", "Travel Hub returned an incomplete API response. Check the HTTPS connection and retry.")
	}
	if poll, ok := out.(*hubPoll); ok && (poll.Owned == nil || poll.Offers == nil) {
		return hubResponseError("api", "Travel Hub returned an incomplete trip list. Local travel custody was retained.")
	}
	return nil
}

func hubCipher(realmKey string) (cipher.AEAD, error) {
	key := sha256.Sum256([]byte("digital-familiar/global-checkpoint/v1\x00" + realmKey))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
func sealHubCheckpoint(key, trip string, f Familiar, recoveryHome string) (string, error) {
	a, err := hubCipher(key)
	if err != nil {
		return "", err
	}
	plain, err := json.Marshal(hubCheckpoint{Trip: trip, ID: f.ID, Familiar: f, RecoveryHome: recoveryHome})
	if err != nil || len(plain) > 1280000 {
		return "", errors.New("familiar checkpoint is too large for global travel")
	}
	defer clear(plain)
	nonce := make([]byte, a.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(a.Seal(nonce, nonce, plain, []byte(trip+"|"+f.ID))), nil
}
func openHubCheckpoint(key string, t HubTrip, snapshot string) (Familiar, error) {
	var p hubCheckpoint
	a, err := hubCipher(key)
	if err != nil {
		return p.Familiar, err
	}
	raw, err := base64.StdEncoding.DecodeString(snapshot)
	if err != nil || len(raw) < a.NonceSize()+a.Overhead() {
		return p.Familiar, errors.New("invalid encrypted familiar checkpoint")
	}
	raw, err = a.Open(nil, raw[:a.NonceSize()], raw[a.NonceSize():], []byte(t.ID+"|"+t.Familiar))
	if err != nil {
		return p.Familiar, errors.New("checkpoint requires the original household’s private state")
	}
	defer clear(raw)
	if json.Unmarshal(raw, &p) != nil || p.Trip != t.ID || p.ID != t.Familiar || p.Familiar.ID != t.Familiar ||
		p.Familiar.Owner != digest([]byte(key)) || p.Familiar.Epoch == 0 || p.Familiar.Epoch >= t.Epoch ||
		!checkpointHomeMatches(p, t) || p.Familiar.Preferences == nil || p.Familiar.Relationships == nil {
		return Familiar{}, errors.New("checkpoint identity or ownership does not match the trip")
	}
	return p.Familiar, nil
}

func checkpointHomeMatches(p hubCheckpoint, t HubTrip) bool {
	if p.RecoveryHome != "" {
		return hubIdentifier(p.RecoveryHome, 64) && p.RecoveryHome == t.Source && p.RecoveryHome == t.Home
	}
	return p.Familiar.Home == t.Home
}

func hubAppearance(f Familiar) guestAppearance {
	m := f.mind()
	p := map[string]string{}
	for i, c := range PaletteOf(f) {
		if c != "" {
			p[hubPaletteRoles[i]] = c
		}
	}
	appearance := f.Appearance
	if appearance == "" {
		appearance = "silver wolf"
	}
	projection := guestAppearance{Name: f.Name, Species: m.Species, Appearance: appearance, Palette: p}
	if collar := CollarOf(f); collar.Style != "" {
		projection.Collar = &collar
	}
	return projection
}

var hubPaletteRoles = [...]string{"base", "light", "dark", "ear", "nose", "eye", "mark"}

func initHubState(d *Durable) *hubState {
	if d.Global == nil {
		d.Global = &hubState{}
	}
	if d.Global.Out == nil {
		d.Global.Out = make(map[string]hubDeparture)
	}
	if d.Global.Visits == nil {
		d.Global.Visits = make(map[string]hubGuest)
	}
	if d.Global.Returns == nil {
		d.Global.Returns = make(map[string]hubReturn)
	}
	return d.Global
}
func hubPending(d *Durable) int {
	if d.Global == nil {
		return 0
	}
	return len(d.Global.Out) + len(d.Global.Visits) + len(d.Global.Returns) + len(d.Global.Events)
}
func globalClaimed(d *Durable, fid string) bool {
	if d.Global == nil {
		return false
	}
	for _, j := range d.Global.Out {
		if j.Familiar.ID == fid {
			return true
		}
	}
	for _, j := range d.Global.Returns {
		if j.Familiar.ID == fid {
			return true
		}
	}
	return false
}
func (h *Host) hubLink() (link hubLink) {
	h.DB.view(func(d *Durable) {
		if d.Global != nil && d.Global.Link.Realm == realm(d) {
			link = d.Global.Link
		}
	})
	return
}

func (h *Host) enrollHub(ctx context.Context, c Command) (HubStatus, error) {
	operation := "enroll"
	if c.Action == "global-pair-device" {
		operation = "pair-device"
	}
	endpoint, err := hubEndpoint(c.Target)
	if err != nil {
		return h.hubStatus(), err
	}
	if !hubIdentifier(c.Text, 64) {
		if operation == "pair-device" {
			return h.hubStatus(), errors.New("enter the ten-minute code issued for this device")
		}
		return h.hubStatus(), errors.New("enter the private portal household key")
	}
	if h.routes.contact(h.ID).Conflict {
		return h.hubStatus(), errors.New("resolve duplicate host identity before enrollment")
	}
	var link hubLink
	err = h.DB.update(func(d *Durable) error {
		if d.BackupHold || d.Retirement != nil {
			return errors.New("activate this host before enrollment")
		}
		state := initHubState(d)
		link = state.Link
		if link.URL != "" && (link.URL != endpoint || link.Realm != realm(d)) {
			return errors.New("this host already belongs to another travel hub configuration")
		}
		if link.URL == "" {
			link = hubLink{URL: endpoint, Token: id() + id(), Realm: realm(d)}
		}
		state.Link = link
		return nil
	})
	if err != nil {
		return h.hubStatus(), err
	}
	var result struct {
		Household string `json:"household"`
	}
	err = h.hubPost(ctx, link, c.Text, operation, map[string]any{"host": h.ID, "host_key": link.Token, "label": h.Card().Name, "realm": link.Realm}, &result)
	if err != nil {
		var problem hubOperationError
		if errors.As(err, &problem) {
			switch problem.Reason {
			case "pair-household-hosts-first":
				return h.hubStatus(), errors.New("Pair this device into the existing local household under Devices, then retry enrollment.")
			case "device-code-unavailable":
				return h.hubStatus(), errors.New("This device code expired, was used, or belongs to another device. Generate a fresh code in the portal.")
			case "unknown-operation", "connections-schema-required":
				if operation == "pair-device" {
					return h.hubStatus(), errors.New("This portal still uses legacy enrollment. Ask the household owner to enroll this paired device, or update the portal.")
				}
			}
		}
		return h.hubStatus(), err
	}
	if !hubIdentifier(result.Household, 32) {
		return h.hubStatus(), errors.New("invalid enrolled household")
	}
	err = h.DB.update(func(d *Durable) error {
		if d.Global.Link.Token != link.Token || d.Global.Link.Realm != realm(d) {
			return errors.New("host enrollment changed")
		}
		d.Global.Link.Household = result.Household
		return nil
	})
	return h.hubStatus(), err
}

func globalMinutes(raw string) (int, error) {
	if raw == "" {
		return 30, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > 240 {
		return 0, errors.New("visit must last from 1 to 240 minutes")
	}
	return n, nil
}

func (h *Host) departHub(ctx context.Context, link hubLink, c Command) (HubTrip, error) {
	var t HubTrip
	if h.stopRequested.Load() {
		return t, errors.New("the runtime is shutting down")
	}
	if _, busy := h.activeJobs.LoadOrStore(c.ID, true); busy {
		return t, errors.New("another owner operation is in progress")
	}
	defer h.activeJobs.Delete(c.ID)
	minutes, err := globalMinutes(c.Value)
	if err != nil {
		return t, err
	}
	if !hubIdentifier(c.Target, 64) || c.Target == h.ID || h.routes.contact(h.ID).Conflict {
		return t, errors.New("choose an eligible foreign destination")
	}
	var dir hubDirectory
	if err = h.hubPost(ctx, link, link.Token, "directory", nil, &dir); err != nil {
		return t, err
	}
	found := false
	for _, d := range dir.Destinations {
		if d.Host == c.Target {
			found = true
			break
		}
	}
	if !found {
		return t, errors.New("destination is not accepting this household")
	}
	// An explicit per-trip choice binds the portal's recovery route without
	// editing the permanent home in the sealed familiar snapshot.
	if c.Other != "" && (c.Other != h.ID || !contains(dir.Homes, h.ID)) {
		return t, errors.New("temporary travel home must be the current host enrolled in this household")
	}
	tx := id()
	var j hubDeparture
	err = h.DB.update(func(d *Durable) error {
		f, ok := d.Residents[c.ID]
		if !ok {
			return errAbsent
		}
		active := tripOf(f)
		_, localTrip := d.Trips[c.ID]
		if d.Draining || d.BackupHold || d.Retirement != nil || globalClaimed(d, c.ID) ||
			active.Phase == "Travelling" || active.Phase == "Visiting" || active.Phase == "Returning" || localTrip {
			return errors.New("finish local travel and enable hosting before departure")
		}
		if c.Other == "" && (!hubIdentifier(f.Home, 64) || d.Revoked[f.Home].ID != "" ||
			(f.Home != h.ID && d.Peers[f.Home].ID == "")) {
			return errors.New("open Familiar home to set a trusted permanent home or choose a temporary travel home")
		}
		if c.Other == "" && dir.Homes != nil && !contains(dir.Homes, f.Home) {
			return errors.New("enroll-home-first: open Familiar home to enroll or reassign the permanent home, or choose a temporary travel home")
		}
		if len(d.Global.Out) >= 16 {
			return errors.New("finish pending global handoffs first")
		}
		f.setLife(globalDepartureLife(f))
		checkpoint, e := sealHubCheckpoint(d.RealmKey, tx, f, c.Other)
		if e != nil {
			return e
		}
		j = hubDeparture{Familiar: f, Target: c.Target, Minutes: minutes, Snapshot: checkpoint, RecoveryHome: c.Other}
		initHubState(d).Out[tx] = j
		h.desktopHolds.Delete(f.ID)
		cancelDialogue(d, f.ID)
		cancelFetch(d, f.ID)
		leaveHouse(d, f.ID)
		delete(d.HouseExits, f.ID)
		interruptWork(d, f.ID)
		delete(d.Positions, f.ID)
		delete(d.Residents, f.ID)
		return nil
	})
	if err != nil {
		return t, err
	}
	h.minds.cancel(c.ID)
	t, err = h.flushDeparture(ctx, link, tx, j)
	if err != nil {
		var pending bool
		h.DB.view(func(d *Durable) { _, pending = d.Global.Out[tx] })
		if pending {
			// An interrupted response can follow a committed departure. Only the
			// durable journal may retry the same transaction ID.
			return HubTrip{ID: tx, State: "pending", Appearance: hubAppearance(j.Familiar)}, nil
		}
	}
	return t, err
}

func globalDepartureLife(f Familiar) Life {
	l := f.life()
	chooseActivity(&f, &l, "resting", "rest before travelling", "Resting before a visit.", 20)
	// The existing work/partner identifiers refer to the origin's local world.
	l.Partner, l.Session = "", ""
	return l
}

func (h *Host) flushDeparture(ctx context.Context, link hubLink, tx string, j hubDeparture) (HubTrip, error) {
	var t HubTrip
	f := j.Familiar
	home := j.RecoveryHome
	if home == "" {
		home = f.Home
	}
	err := h.hubPost(ctx, link, link.Token, "depart", map[string]any{"id": tx, "familiar": f.ID, "home": home,
		"epoch": f.Epoch, "destination": j.Target, "minutes": j.Minutes, "appearance": hubAppearance(f).portalProjection(), "snapshot": j.Snapshot}, &t)
	if err != nil {
		var reject hubOperationError
		if errors.As(err, &reject) && (reject.Code == 400 || reject.Code == 403 || reject.Code == 409) {
			if _, cancelErr := h.cancelDeparture(ctx, link, tx, j); cancelErr != nil {
				return t, cancelErr
			}
		}
		return t, err
	}
	if t.ID != tx || t.Familiar != f.ID || t.Source != h.ID || t.Epoch < f.Epoch || !contains([]string{"queued", "visiting", "waiting", "done"}, t.State) {
		return t, errors.New("departure receipt did not match the local journal")
	}
	err = h.DB.update(func(d *Durable) error {
		d.Seen[f.ID] = max(d.Seen[f.ID], t.Epoch)
		delete(d.Global.Out, tx)
		return nil
	})
	return t, err
}

func (h *Host) cancelDeparture(ctx context.Context, link hubLink, tx string, j hubDeparture) (bool, error) {
	var out struct {
		Cancelled bool `json:"cancelled"`
	}
	if err := h.hubPost(ctx, link, link.Token, "cancel", map[string]any{"id": tx}, &out); err != nil {
		return false, err
	}
	if !out.Cancelled {
		return false, nil
	}
	err := h.DB.update(func(d *Durable) error {
		if _, ok := d.Global.Out[tx]; !ok {
			return nil
		}
		f := j.Familiar
		if d.Residents[f.ID].ID != "" || d.Seen[f.ID] > f.Epoch {
			return fmt.Errorf("departure cancelled but local ownership conflicts for %s", f.ID)
		}
		d.Residents[f.ID] = f
		delete(d.Global.Out, tx)
		return nil
	})
	return out.Cancelled, err
}
