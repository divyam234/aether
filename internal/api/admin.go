package api

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	gendb "github.com/divyam234/aether/gen/db"
	"github.com/divyam234/aether/gen/oas"
	"github.com/divyam234/aether/internal/auth"
)

func (h *Handler) ListServerJobs(ctx context.Context, params oas.ListServerJobsParams) (oas.ListServerJobsRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.ListServerJobsUnauthorized)(&e), nil
	}
	if claims.Role != "admin" {
		e := errEnv("forbidden", "admin role required")
		return (*oas.ListServerJobsForbidden)(&e), nil
	}

	limit := int32(30)
	if params.Limit.Set && params.Limit.Value > 0 {
		limit = params.Limit.Value
	}

	var activeCount, pendingCount int64
	_ = h.pool.QueryRow(ctx, gendb.RenderSchema(`
		SELECT
			COUNT(*) FILTER (WHERE state = 'running')::bigint,
			COUNT(*) FILTER (WHERE state IN ('available', 'scheduled', 'retryable', 'pending'))::bigint
		FROM /* TEMPLATE: schema */river_job
	`)).Scan(&activeCount, &pendingCount)

	rows, err := h.pool.Query(ctx, gendb.RenderSchema(`
		SELECT id, kind, queue, state::text, attempt, created_at, attempted_at
		FROM /* TEMPLATE: schema */river_job
		ORDER BY id DESC
		LIMIT $1
	`), limit)
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.ListServerJobsInternalServerError)(&e), nil
	}
	defer rows.Close()

	items := make([]oas.ServerJob, 0)
	for rows.Next() {
		var (
			id          int64
			kind        string
			queue       string
			state       string
			attempt     int32
			createdAt   time.Time
			attemptedAt pgtype.Timestamptz
		)
		if err := rows.Scan(&id, &kind, &queue, &state, &attempt, &createdAt, &attemptedAt); err != nil {
			continue
		}
		sj := oas.ServerJob{
			ID:        id,
			Kind:      kind,
			Queue:     queue,
			State:     state,
			Attempt:   attempt,
			CreatedAt: createdAt,
		}
		if attemptedAt.Valid {
			sj.AttemptedAt = oas.NewOptDateTime(attemptedAt.Time)
		}
		items = append(items, sj)
	}
	return &oas.ServerJobListResponse{
		Items:        items,
		ActiveCount:  activeCount,
		PendingCount: pendingCount,
	}, nil
}

func (h *Handler) StopActiveStream(ctx context.Context, params oas.StopActiveStreamParams) (oas.StopActiveStreamRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.StopActiveStreamUnauthorized)(&e), nil
	}
	if claims.Role != "admin" {
		e := errEnv("forbidden", "admin role required")
		return (*oas.StopActiveStreamForbidden)(&e), nil
	}
	if h.hub == nil || !h.hub.StopStream(params.StreamId) {
		e := errEnv("not_found", "active stream not found")
		return (*oas.StopActiveStreamNotFound)(&e), nil
	}
	return &oas.StopActiveStreamNoContent{}, nil
}

func (h *Handler) ListUsers(ctx context.Context) (oas.ListUsersRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.ListUsersUnauthorized)(&e), nil
	}
	if claims.Role != "admin" {
		e := errEnv("forbidden", "admin role required")
		return (*oas.ListUsersForbidden)(&e), nil
	}
	rows, err := h.queries.ListUsers(ctx)
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.ListUsersInternalServerError)(&e), nil
	}
	items := make([]oas.User, 0, len(rows))
	for _, r := range rows {
		items = append(items, toOASUser(r))
	}
	return &oas.UserListResponse{Items: items}, nil
}

func (h *Handler) UpdateUserRole(ctx context.Context, req *oas.UpdateUserRoleRequest, params oas.UpdateUserRoleParams) (oas.UpdateUserRoleRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.UpdateUserRoleUnauthorized)(&e), nil
	}
	if claims.Role != "admin" {
		e := errEnv("forbidden", "admin role required")
		return (*oas.UpdateUserRoleForbidden)(&e), nil
	}
	targetID := fromOasUUID(params.UserId)
	if targetID == claims.UserID && string(req.Role) != "admin" {
		e := errEnv("invalid_input", "cannot demote your own admin account")
		return (*oas.UpdateUserRoleBadRequest)(&e), nil
	}
	u, err := h.queries.UpdateUserRole(ctx, gendb.UpdateUserRoleParams{
		ID:   targetID,
		Role: string(req.Role),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			e := errEnv("not_found", "user not found")
			return (*oas.UpdateUserRoleNotFound)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.UpdateUserRoleInternalServerError)(&e), nil
	}
	out := toOASUser(u)
	return &out, nil
}

func (h *Handler) DeleteUser(ctx context.Context, params oas.DeleteUserParams) (oas.DeleteUserRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.DeleteUserUnauthorized)(&e), nil
	}
	if claims.Role != "admin" {
		e := errEnv("forbidden", "admin role required")
		return (*oas.DeleteUserForbidden)(&e), nil
	}
	targetID := fromOasUUID(params.UserId)
	if targetID == claims.UserID {
		e := errEnv("invalid_input", "cannot delete your own account")
		return (*oas.DeleteUserBadRequest)(&e), nil
	}
	n, err := h.queries.DeleteUser(ctx, targetID)
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.DeleteUserInternalServerError)(&e), nil
	}
	if n == 0 {
		e := errEnv("not_found", "user not found")
		return (*oas.DeleteUserNotFound)(&e), nil
	}
	return &oas.DeleteUserNoContent{}, nil
}
