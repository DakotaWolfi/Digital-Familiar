package familiar

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"
)

const Protocol = 1
const MiB = 1024 * 1024
const maxWire = 4 * MiB

func id() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}
func digest(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

var simulationClock = time.Now

func now() int64 { return simulationClock().Unix() }

var errAbsent = errors.New("familiar is not active here")

type Memory struct {
	ID, Kind, Text, Visibility, Other string
	At                                int64
	Repeated                          int   `json:",omitempty"`
	LastAt                            int64 `json:",omitempty"`
}
type Journey struct {
	Tx, From, To, Reason string
	Epoch                uint64
	At                   int64
}
type Scheduler struct {
	Activity    string
	Next, Steps int64
}
type Familiar struct {
	ID, Owner, Name, Appearance, Personality, Emotion, Home string
	Epoch                                                   uint64
	Memories                                                []Memory
	Relationships                                           map[string]int
	Preferences                                             map[string][]string
	Sharing                                                 string
	ShareWith                                               []string
	RemoteInference                                         string
	Schedule                                                Scheduler
	History                                                 []Journey
}

func (f *Familiar) remember(kind, text, other, vis string) {
	f.Memories = append(f.Memories, Memory{ID: id(), Kind: kind, Text: text, Visibility: vis, Other: other, At: now()})
}

type Transfer struct {
	ID, Source, Target, Reason string
	Familiar                   Familiar
}
type Outbox struct {
	Transfer Transfer
	Phase    string
}
type Receipt struct {
	Finalized                             bool
	Source, Target, Familiar, Hash, Phase string
	Epoch                                 uint64
}
type Peer struct{ ID, Name, Address, Role string }
type Invite struct {
	Host    Peer
	Code    string
	Expires int64
	Owner   string
}
type ModelConfig struct {
	LanguageCorrection                        bool `json:",omitempty"`
	Background                                bool `json:",omitempty"`
	Engine, URL, Model                        string
	Provide, SocialDialogue                   bool
	Workers                                   int
	Accelerated                               bool
	MinimumRAMMiB                             int
	ContextBytes, ReplyTokens, TimeoutSeconds int  `json:",omitempty"`
	SharePrivateContext                       bool `json:",omitempty"`
}
type ResidentBudget struct{ RAMMiB, StateKiB int }
type Config struct {
	Theme                                                                                   string          `json:",omitempty"`
	Graphics                                                                                string          `json:",omitempty"`
	ReducedMotion                                                                           bool            `json:",omitempty"`
	Habitat                                                                                 string          `json:",omitempty"`
	Desktop                                                                                 *DesktopHabitat `json:",omitempty"`
	Language                                                                                string          `json:",omitempty"`
	ResidentLimits                                                                          map[string]ResidentBudget
	Name, Role, Profile                                                                     string
	MaxResidents, ReservedSlots, ReserveRAMMiB, PerFamiliarMiB, PerStateKiB, ReserveDiskMiB int
	MaxCPUPercent, MaxTempC, MinBattery, CustomFPS, CustomTickSeconds                       int
	AutoCapacity, LowPower, Discover                                                        bool
	ShutdownPolicy, Sanctuary, Advertise                                                    string
	Model                                                                                   ModelConfig
}

func defaults(name string) Config {
	return Config{Desktop: &DesktopHabitat{Mode: "primary"}, Name: name, Role: "general", Profile: "Balanced", MaxResidents: 8, AutoCapacity: true,
		ReserveRAMMiB: 512, PerFamiliarMiB: 96, PerStateKiB: 512, ReserveDiskMiB: 64, MaxCPUPercent: 95, MaxTempC: 82, MinBattery: 12,
		CustomFPS: 12, CustomTickSeconds: 45, Discover: true, ShutdownPolicy: "persist", Model: ModelConfig{Workers: 1, MinimumRAMMiB: 1024}}
}

type Durable struct {
	PigmentBuildings map[string]PigmentReserve `json:",omitempty"`
	PigmentRequests  map[string]PigmentRequest `json:",omitempty"`
	CanvasSettings   *CanvasSettings           `json:",omitempty"`
	ArtworkInference *ArtworkInferenceSettings `json:",omitempty"`
	FragmentColours  map[string]int            `json:",omitempty"`
	LastItemCycle    int64                     `json:",omitempty"`
	Cycle            CycleStats                `json:",omitzero"`

	Global           *hubState                  `json:",omitempty"`
	Printing         *PrintSettings             `json:",omitempty"`
	PrintUI          *bool                      `json:",omitempty"`
	PrintLog         []PrintedEvent             `json:",omitempty"`
	BackupHold       bool                       `json:",omitempty"`
	RestoreFrom      string                     `json:",omitempty"`
	PendingIdentity  *Durable                   `json:",omitempty"`
	Retirement       *HostRevocation            `json:",omitempty"`
	Revoked          map[string]HostRevocation  `json:",omitempty"`
	HostCards        map[string]HostIdentity    `json:",omitempty"`
	HostSeen         map[string]int64           `json:",omitempty"`
	ResourceProfile  *ResourceProfile           `json:",omitempty"`
	ResourceStock    map[string]ResourceStock   `json:",omitempty"`
	Travel           *TravelSettings            `json:",omitempty"`
	Trips            map[string]Expedition      `json:",omitempty"`
	Community        *CommunitySettings         `json:",omitempty"`
	Wear             *WearSettings              `json:",omitempty"`
	WearTime         int64                      `json:",omitempty"`
	HouseExits       map[string]ExteriorExit    `json:",omitempty"`
	PigmentRemainder Pigment                    `json:",omitzero"`
	PaintingDrafts   map[string]PaintingDraft   `json:",omitempty"`
	Pigments         Pigment                    `json:",omitzero"`
	MosaicDrafts     map[string]MosaicDraft     `json:",omitempty"`
	Artworks         map[string]Artwork         `json:",omitempty"`
	PixelStatus      PixelStatus                `json:",omitempty,omitzero"`
	LastPixel        int64                      `json:",omitempty"`
	ImagePatches     map[string][]ImagePatch    `json:",omitempty"`
	PixelCollection  *PixelCollection           `json:",omitempty"`
	Clutter          *Clutter                   `json:",omitempty"`
	LastCleanup      int64                      `json:",omitempty"`
	HouseOccupants   map[string]string          `json:",omitempty"`
	Dialogue         map[string]DialogueSession `json:",omitempty"`
	Fetch            map[string]FetchGame       `json:",omitempty"`
	Habitat          *HabitatSettings           `json:",omitempty"`

	LastVisitorSupply int64  `json:",omitempty"`
	LastSupply        int64  `json:",omitempty"`
	SupplyCursor      string `json:",omitempty"`

	LastDiscovery int64              `json:",omitempty"`
	WorldSettings *WorldSettings     `json:",omitempty"`
	Projects      map[string]Project `json:",omitempty"`
	Work          map[string]Work    `json:",omitempty"`
	Positions     map[string][2]int  `json:",omitempty"`
	Recipes       map[string]Recipe  `json:",omitempty"`

	UpdateResidents                 []string            `json:",omitempty"`
	UpdateHost                      string              `json:",omitempty"`
	UpdateLocked, UpdateWasDraining bool                `json:",omitempty"`
	UpdateExpected, UpdateOriginal  string              `json:",omitempty"`
	Deletions                       map[string]Deletion `json:",omitempty"`
	LastFailure                     string              `json:",omitempty"`
	Edition                         int                 `json:",omitempty"`
	Objects                         map[string]Toy      `json:",omitempty"`
	Version                         int
	PrivateKey, RealmKey, Token     string
	Config                          Config
	Peers                           map[string]Peer
	Residents                       map[string]Familiar
	Out                             map[string]Outbox
	Staged                          map[string]Transfer
	Receipts                        map[string]Receipt
	Seen                            map[string]uint64
	Reservations                    map[string]string
	InviteCode, InvitePeer          string
	InviteUntil                     int64
	Draining, ResumeOnRestart       bool
}
type Resident struct {
	Guest                                         *GuestIdentity `json:",omitempty"`
	Position                                      [2]int         `json:",omitempty,omitzero"`
	Expedition                                    *Expedition    `json:",omitempty"`
	Collar                                        Collar         `json:",omitempty,omitzero"`
	SpeechMode                                    string         `json:",omitempty"`
	Species                                       string         `json:",omitempty"`
	Palette                                       Palette
	Scene                                         Scene
	Personality                                   string
	ID, Name, Home, Appearance, Activity, Emotion string
	Epoch                                         uint64
}
type Handover struct{ ID, Familiar, From, To, Phase string }
type Summary struct {
	Theme                                                                                                string `json:",omitempty"`
	Graphics                                                                                             string `json:",omitempty"`
	ReducedMotion                                                                                        bool   `json:",omitempty"`
	Identity                                                                                             HostIdentity
	HostRevocations                                                                                      []HostRevocation `json:",omitempty"`
	HabitatResources                                                                                     []ResourceOffer  `json:",omitempty"`
	Travel                                                                                               *VisitorSummary  `json:",omitempty"`
	IdentifyDisplays                                                                                     int64            `json:",omitempty"`
	Desktop                                                                                              *DesktopHabitat  `json:",omitempty"`
	Language                                                                                             string           `json:",omitempty"`
	WorldPaused                                                                                          bool
	Version                                                                                              string
	Deletions                                                                                            []Deletion
	Objects                                                                                              []Toy
	ReturnPath                                                                                           bool
	Stages                                                                                               []StageEvent
	ResidentLimits                                                                                       map[string]ResidentBudget
	Transfers                                                                                            []Handover
	AdmissionIssue                                                                                       string
	SupportedInference                                                                                   []string
	ModelReady                                                                                           bool
	Host                                                                                                 Peer
	Peers                                                                                                []Peer
	Protocol                                                                                             int
	Owner                                                                                                string
	Residents                                                                                            []Resident
	Guests                                                                                               []Resident `json:",omitempty"`
	Outgoing                                                                                             map[string]string
	Reserved                                                                                             []string
	Capacity, Current, Available, Recommended, ReservedSlots, PerFamiliarMiB, PerStateKiB, ReserveRAMMiB int
	Draining, LowPower                                                                                   bool
	Profile                                                                                              string
	Hardware                                                                                             Hardware
	Performance                                                                                          Performance
}
type Job struct{ ID, Destination string }
type Progress struct {
	ID, Source, Destination, Phase, Detail string
	Alternatives                           []Peer
	Ready                                  bool
}
type Report struct {
	Items               []Progress
	Ready, SafeShutdown bool
}
type Command struct {
	X, Y                                                 int
	Via                                                  string
	Action, ID, Other, Target, Reason, Name, Text, Value string
	Hosts                                                []string
	Jobs                                                 []Job
	Reserve                                              bool
	Settings                                             *Config
	Invitation                                           *Invite
	Card                                                 *Peer
}
