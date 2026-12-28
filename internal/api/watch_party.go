package api

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/divyam234/aether/gen/oas"
	"github.com/divyam234/aether/internal/watchparty"
)

func (h *Handler) CreateWatchParty(ctx context.Context, req *oas.CreateWatchPartyRequest) (oas.CreateWatchPartyRes, error) {
	pid, err := h.requireProfileID(ctx)
	if err != nil {
		e := errEnv("unauthorized", err.Error())
		return (*oas.CreateWatchPartyUnauthorized)(&e), nil
	}
	mediaID := fromOasUUID(req.MediaItemId)
	if _, err := h.queries.GetMediaItem(ctx, mediaID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			e := errEnv("not_found", "media item not found")
			return (*oas.CreateWatchPartyNotFound)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.CreateWatchPartyInternalServerError)(&e), nil
	}
	label := h.profileLabel(ctx, pid)
	var epID *uuid.UUID
	if req.EpisodeId.Set {
		id := fromOasUUID(req.EpisodeId.Value)
		epID = &id
	}
	snap := h.watchParty.Create(pid, label, mediaID, epID)
	out := toOASWatchParty(snap)
	return &out, nil
}

func (h *Handler) GetWatchParty(ctx context.Context, params oas.GetWatchPartyParams) (oas.GetWatchPartyRes, error) {
	snap, err := h.watchParty.Get(params.Code)
	if err != nil {
		if errors.Is(err, watchparty.ErrRoomNotFound) {
			e := errEnv("not_found", "watch party not found")
			return (*oas.GetWatchPartyNotFound)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.GetWatchPartyInternalServerError)(&e), nil
	}
	out := toOASWatchParty(snap)
	return &out, nil
}

func (h *Handler) JoinWatchParty(ctx context.Context, params oas.JoinWatchPartyParams) (oas.JoinWatchPartyRes, error) {
	pid, err := h.requireProfileID(ctx)
	if err != nil {
		e := errEnv("unauthorized", err.Error())
		return (*oas.JoinWatchPartyUnauthorized)(&e), nil
	}
	snap, err := h.watchParty.Join(params.Code, pid, h.profileLabel(ctx, pid))
	if err != nil {
		if errors.Is(err, watchparty.ErrRoomNotFound) {
			e := errEnv("not_found", "watch party not found")
			return (*oas.JoinWatchPartyNotFound)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.JoinWatchPartyInternalServerError)(&e), nil
	}
	out := toOASWatchParty(snap)
	return &out, nil
}

func (h *Handler) UpdateWatchPartyState(ctx context.Context, req *oas.UpdateWatchPartyStateRequest, params oas.UpdateWatchPartyStateParams) (oas.UpdateWatchPartyStateRes, error) {
	pid, err := h.requireProfileID(ctx)
	if err != nil {
		e := errEnv("unauthorized", err.Error())
		return (*oas.UpdateWatchPartyStateUnauthorized)(&e), nil
	}
	rate := 1.0
	if req.PlaybackRate.Set && req.PlaybackRate.Value > 0 {
		rate = req.PlaybackRate.Value
	}
	snap, err := h.watchParty.UpdateState(params.Code, pid, req.IsPlaying, req.PositionSeconds, rate)
	if err != nil {
		if errors.Is(err, watchparty.ErrRoomNotFound) {
			e := errEnv("not_found", "watch party not found")
			return (*oas.UpdateWatchPartyStateNotFound)(&e), nil
		}
		if errors.Is(err, watchparty.ErrNotParticipant) {
			e := errEnv("forbidden", err.Error())
			return (*oas.UpdateWatchPartyStateForbidden)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.UpdateWatchPartyStateInternalServerError)(&e), nil
	}
	out := toOASWatchParty(snap)
	return &out, nil
}

func (h *Handler) LeaveWatchParty(ctx context.Context, params oas.LeaveWatchPartyParams) (oas.LeaveWatchPartyRes, error) {
	pid, err := h.requireProfileID(ctx)
	if err != nil {
		e := errEnv("unauthorized", err.Error())
		return (*oas.LeaveWatchPartyUnauthorized)(&e), nil
	}
	if err := h.watchParty.Leave(params.Code, pid); err != nil {
		if errors.Is(err, watchparty.ErrRoomNotFound) {
			e := errEnv("not_found", "watch party not found")
			return (*oas.LeaveWatchPartyNotFound)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.LeaveWatchPartyInternalServerError)(&e), nil
	}
	return &oas.LeaveWatchPartyNoContent{}, nil
}

func (h *Handler) profileLabel(ctx context.Context, pid uuid.UUID) string {
	if p, err := h.queries.GetProfileByID(ctx, pid); err == nil && p.Name != "" {
		return p.Name
	}
	return pid.String()
}

func toOASWatchParty(s watchparty.Snapshot) oas.WatchPartyState {
	out := oas.WatchPartyState{
		Code:            s.Code,
		HostProfileId:   toOasUUID(s.HostProfileID),
		MediaItemId:     toOasUUID(s.MediaItemID),
		IsPlaying:       s.IsPlaying,
		PositionSeconds: s.PositionSeconds,
		PlaybackRate:    s.PlaybackRate,
		UpdatedAt:       s.UpdatedAt,
		Participants:    s.Participants,
	}
	if s.EpisodeID != nil {
		out.EpisodeId = oas.NewOptUUID(toOasUUID(*s.EpisodeID))
	}
	return out
}
