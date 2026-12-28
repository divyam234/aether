package watchparty

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/divyam234/aether/internal/telemetry"
)

func TestWatchPartyLifecycleAndDriftProjection(t *testing.T) {
	hub := telemetry.NewHub()
	mgr := NewManager(hub)

	hostID := uuid.New()
	mediaID := uuid.New()

	snap := mgr.Create(hostID, "Alice", mediaID, nil)
	if len(snap.Code) != 6 || len(snap.Participants) != 1 || snap.Participants[0] != "Alice" {
		t.Fatalf("unexpected create snapshot: %+v", snap)
	}

	bobID := uuid.New()
	outsiderID := uuid.New()

	joined, err := mgr.Join(snap.Code, bobID, "Bob")
	if err != nil {
		t.Fatalf("Join failed: %v", err)
	}
	if len(joined.Participants) != 2 {
		t.Fatalf("expected 2 participants, got %+v", joined.Participants)
	}

	// Non-participant must be rejected from mutating room state
	if _, err := mgr.UpdateState(snap.Code, outsiderID, true, 10.0, 1.0); err != ErrNotParticipant {
		t.Fatalf("expected ErrNotParticipant for outsider, got %v", err)
	}

	if _, err := mgr.UpdateState(snap.Code, bobID, true, 100.0, 2.0); err != nil {
		t.Fatalf("UpdateState failed: %v", err)
	}
	time.Sleep(60 * time.Millisecond)

	projected, err := mgr.Get(snap.Code)
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if !projected.IsPlaying || projected.PositionSeconds <= 100.05 {
		t.Fatalf("expected drift-projected position > 100.05, got %+v", projected)
	}

	if err := mgr.Leave(snap.Code, bobID); err != nil {
		t.Fatalf("Leave(Bob) failed: %v", err)
	}
	if err := mgr.Leave(snap.Code, hostID); err != nil {
		t.Fatalf("Leave(Alice) failed: %v", err)
	}
	if _, err := mgr.Get(snap.Code); err != ErrRoomNotFound {
		t.Fatalf("expected room to auto-close when empty, got err=%v", err)
	}
}
