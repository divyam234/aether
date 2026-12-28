package watchparty

import (
	"crypto/rand"
	"errors"
	"math/big"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/divyam234/aether/internal/telemetry"
)

var (
	ErrRoomNotFound   = errors.New("watch party room not found")
	ErrNotParticipant = errors.New("not a participant in this watch party")
)

const idleRoomTTL = 4 * time.Hour

type Room struct {
	Code            string
	HostProfileID   uuid.UUID
	MediaItemID     uuid.UUID
	EpisodeID       *uuid.UUID
	IsPlaying       bool
	PositionSeconds float64
	PlaybackRate    float64
	UpdatedAt       time.Time
	LastActivity    time.Time
	Participants    map[uuid.UUID]string
}

type Snapshot struct {
	Code            string     `json:"code"`
	HostProfileID   uuid.UUID  `json:"hostProfileId"`
	MediaItemID     uuid.UUID  `json:"mediaItemId"`
	EpisodeID       *uuid.UUID `json:"episodeId,omitempty"`
	IsPlaying       bool       `json:"isPlaying"`
	PositionSeconds float64    `json:"positionSeconds"`
	PlaybackRate    float64    `json:"playbackRate"`
	UpdatedAt       time.Time  `json:"updatedAt"`
	Participants    []string   `json:"participants"`
}

// Manager coordinates real-time Watch Party (SyncPlay) rooms and broadcasts state
// changes instantaneously over AETHER's SSE hub with server-clock drift compensation.
type Manager struct {
	mu    sync.RWMutex
	rooms map[string]*Room
	hub   *telemetry.Hub
}

func NewManager(hub *telemetry.Hub) *Manager {
	return &Manager{
		rooms: make(map[string]*Room),
		hub:   hub,
	}
}

func (m *Manager) Create(hostProfileID uuid.UUID, hostLabel string, mediaItemID uuid.UUID, episodeID *uuid.UUID) Snapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.evictIdleLocked(time.Now().UTC())

	code := generateRoomCode()
	for _, exists := m.rooms[code]; exists; _, exists = m.rooms[code] {
		code = generateRoomCode()
	}

	now := time.Now().UTC()
	room := &Room{
		Code:            code,
		HostProfileID:   hostProfileID,
		MediaItemID:     mediaItemID,
		EpisodeID:       episodeID,
		IsPlaying:       false,
		PositionSeconds: 0,
		PlaybackRate:    1.0,
		UpdatedAt:       now,
		LastActivity:    now,
		Participants:    map[uuid.UUID]string{hostProfileID: hostLabel},
	}
	m.rooms[code] = room
	snap := snapshotRoom(room)
	m.broadcast("watch_party.created", snap)
	return snap
}

func (m *Manager) Get(code string) (Snapshot, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	room, ok := m.rooms[strings.ToUpper(strings.TrimSpace(code))]
	if !ok || time.Since(room.LastActivity) > idleRoomTTL {
		return Snapshot{}, ErrRoomNotFound
	}
	return snapshotRoom(room), nil
}

func (m *Manager) Join(code string, profileID uuid.UUID, participantLabel string) (Snapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	m.evictIdleLocked(now)

	room, ok := m.rooms[strings.ToUpper(strings.TrimSpace(code))]
	if !ok {
		return Snapshot{}, ErrRoomNotFound
	}
	room.Participants[profileID] = participantLabel
	room.LastActivity = now
	snap := snapshotRoom(room)
	m.broadcast("watch_party.joined", snap)
	return snap, nil
}

func (m *Manager) UpdateState(code string, profileID uuid.UUID, isPlaying bool, positionSeconds, playbackRate float64) (Snapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	m.evictIdleLocked(now)

	room, ok := m.rooms[strings.ToUpper(strings.TrimSpace(code))]
	if !ok {
		return Snapshot{}, ErrRoomNotFound
	}
	if _, joined := room.Participants[profileID]; !joined {
		return Snapshot{}, ErrNotParticipant
	}
	if playbackRate <= 0 {
		playbackRate = 1.0
	}
	room.IsPlaying = isPlaying
	room.PositionSeconds = positionSeconds
	room.PlaybackRate = playbackRate
	room.UpdatedAt = now
	room.LastActivity = now

	snap := snapshotRoom(room)
	m.broadcast("watch_party.state", snap)
	return snap, nil
}

func (m *Manager) Leave(code string, profileID uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.evictIdleLocked(time.Now().UTC())

	norm := strings.ToUpper(strings.TrimSpace(code))
	room, ok := m.rooms[norm]
	if !ok {
		return ErrRoomNotFound
	}
	delete(room.Participants, profileID)
	if len(room.Participants) == 0 {
		delete(m.rooms, norm)
		m.broadcast("watch_party.closed", map[string]string{"code": norm})
		return nil
	}
	room.LastActivity = time.Now().UTC()
	snap := snapshotRoom(room)
	m.broadcast("watch_party.left", snap)
	return nil
}

func (m *Manager) evictIdleLocked(now time.Time) {
	for code, room := range m.rooms {
		if now.Sub(room.LastActivity) > idleRoomTTL {
			delete(m.rooms, code)
		}
	}
}

func snapshotRoom(r *Room) Snapshot {
	participants := make([]string, 0, len(r.Participants))
	for _, label := range r.Participants {
		participants = append(participants, label)
	}
	sort.Strings(participants)

	// Project current position forward when playing so late joiners sync immediately.
	pos := r.PositionSeconds
	if r.IsPlaying {
		elapsed := time.Since(r.UpdatedAt).Seconds()
		if elapsed > 0 {
			pos += elapsed * r.PlaybackRate
		}
	}

	return Snapshot{
		Code:            r.Code,
		HostProfileID:   r.HostProfileID,
		MediaItemID:     r.MediaItemID,
		EpisodeID:       r.EpisodeID,
		IsPlaying:       r.IsPlaying,
		PositionSeconds: pos,
		PlaybackRate:    r.PlaybackRate,
		UpdatedAt:       r.UpdatedAt,
		Participants:    participants,
	}
}

func (m *Manager) broadcast(event string, payload any) {
	if m.hub != nil {
		m.hub.Publish(event, payload)
	}
}

const roomAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func generateRoomCode() string {
	var b strings.Builder
	b.Grow(6)
	maxIdx := big.NewInt(int64(len(roomAlphabet)))
	for range 6 {
		n, err := rand.Int(rand.Reader, maxIdx)
		if err != nil {
			b.WriteByte(roomAlphabet[0])
			continue
		}
		b.WriteByte(roomAlphabet[n.Int64()])
	}
	return b.String()
}
