package api

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	gendb "github.com/divyam234/aether/gen/db"
	"github.com/divyam234/aether/gen/oas"
	"github.com/divyam234/aether/internal/auth"
)

func (h *Handler) RegisterUser(ctx context.Context, req *oas.RegisterRequest) (oas.RegisterUserRes, error) {
	bundle, err := h.authSvc.Register(ctx, req.Username, req.Email, req.Password)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrUserExists):
			e := errEnv("user_exists", err.Error())
			return (*oas.RegisterUserConflict)(&e), nil
		case errors.Is(err, auth.ErrInvalidCredentials):
			e := errEnv("invalid_input", err.Error())
			return (*oas.RegisterUserBadRequest)(&e), nil
		case errors.Is(err, auth.ErrRegistrationClosed):
			e := errEnv("registration_closed", err.Error())
			return (*oas.RegisterUserForbidden)(&e), nil
		default:
			e := errEnv("internal_error", err.Error())
			return (*oas.RegisterUserInternalServerError)(&e), nil
		}
	}
	return toOASAuthResponse(bundle), nil
}

func (h *Handler) LoginUser(ctx context.Context, req *oas.LoginRequest) (oas.LoginUserRes, error) {
	bundle, err := h.authSvc.Login(ctx, req.Username, req.Password)
	if err != nil {
		if errors.Is(err, auth.ErrInvalidCredentials) {
			e := errEnv("invalid_credentials", err.Error())
			return (*oas.LoginUserUnauthorized)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.LoginUserInternalServerError)(&e), nil
	}
	return toOASAuthResponse(bundle), nil
}

func (h *Handler) RefreshToken(ctx context.Context, req *oas.RefreshTokenRequest) (oas.RefreshTokenRes, error) {
	bundle, err := h.authSvc.Refresh(ctx, req.RefreshToken)
	if err != nil {
		if errors.Is(err, auth.ErrInvalidToken) {
			e := errEnv("invalid_token", err.Error())
			return (*oas.RefreshTokenUnauthorized)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.RefreshTokenInternalServerError)(&e), nil
	}
	return toOASAuthResponse(bundle), nil
}

func (h *Handler) GetCurrentUser(ctx context.Context) (oas.GetCurrentUserRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.GetCurrentUserUnauthorized)(&e), nil
	}
	u, err := h.queries.GetUserByID(ctx, claims.UserID)
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.GetCurrentUserInternalServerError)(&e), nil
	}
	out := toOASUser(u)
	return &out, nil
}

func (h *Handler) ListProfiles(ctx context.Context) (oas.ListProfilesRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.ListProfilesUnauthorized)(&e), nil
	}
	rows, err := h.queries.ListProfilesByUser(ctx, claims.UserID)
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.ListProfilesInternalServerError)(&e), nil
	}
	items := make([]oas.Profile, 0, len(rows))
	for _, r := range rows {
		items = append(items, toOASProfile(r))
	}
	return &oas.ProfileListResponse{Items: items}, nil
}

func (h *Handler) CreateProfile(ctx context.Context, req *oas.CreateProfileRequest) (oas.CreateProfileRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.CreateProfileUnauthorized)(&e), nil
	}
	p, err := h.authSvc.CreateProfile(
		ctx,
		claims.UserID,
		req.Name,
		req.AvatarUrl.Value,
		req.AccentColor.Value,
		req.Pin.Value,
		req.IsKids.Value,
	)
	if err != nil {
		if errors.Is(err, auth.ErrInvalidCredentials) {
			e := errEnv("invalid_input", err.Error())
			return (*oas.CreateProfileBadRequest)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.CreateProfileInternalServerError)(&e), nil
	}
	out := toOASProfile(p)
	return &out, nil
}

func (h *Handler) SelectProfile(ctx context.Context, req *oas.SelectProfileRequest, params oas.SelectProfileParams) (oas.SelectProfileRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.SelectProfileUnauthorized)(&e), nil
	}
	bundle, err := h.authSvc.SelectProfile(ctx, claims.UserID, fromOasUUID(params.ProfileId), req.Pin.Value)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrInvalidPIN):
			e := errEnv("invalid_pin", err.Error())
			return (*oas.SelectProfileForbidden)(&e), nil
		case errors.Is(err, auth.ErrNotFound):
			e := errEnv("not_found", "profile not found")
			return (*oas.SelectProfileNotFound)(&e), nil
		default:
			e := errEnv("internal_error", err.Error())
			return (*oas.SelectProfileInternalServerError)(&e), nil
		}
	}
	return toOASAuthResponse(bundle), nil
}

func (h *Handler) StartDeviceCode(ctx context.Context, req *oas.DeviceCodeStartRequest) (oas.StartDeviceCodeRes, error) {
	if req.DeviceName == "" {
		e := errEnv("invalid_input", "deviceName is required")
		return (*oas.StartDeviceCodeBadRequest)(&e), nil
	}
	dc, err := h.authSvc.StartDeviceCode(ctx, req.DeviceName)
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.StartDeviceCodeInternalServerError)(&e), nil
	}
	return &oas.DeviceCodeStartResponse{
		DeviceCode:      dc.DeviceCode,
		UserCode:        dc.UserCode,
		ExpiresIn:       600,
		IntervalSeconds: 3,
	}, nil
}

func (h *Handler) AuthorizeDeviceCode(ctx context.Context, req *oas.DeviceCodeAuthorizeRequest) (oas.AuthorizeDeviceCodeRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.AuthorizeDeviceCodeUnauthorized)(&e), nil
	}
	var pid *uuid.UUID
	if req.ProfileId.Set {
		id := fromOasUUID(req.ProfileId.Value)
		pid = &id
	} else if claims.ProfileID != nil {
		pid = claims.ProfileID
	}
	if err := h.authSvc.AuthorizeDeviceCode(ctx, req.UserCode, claims.UserID, pid); err != nil {
		if errors.Is(err, auth.ErrNotFound) {
			e := errEnv("not_found", "device code not found or expired")
			return (*oas.AuthorizeDeviceCodeNotFound)(&e), nil
		}
		if errors.Is(err, auth.ErrForbidden) {
			e := errEnv("forbidden", err.Error())
			return (*oas.AuthorizeDeviceCodeForbidden)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.AuthorizeDeviceCodeInternalServerError)(&e), nil
	}
	return &oas.AuthorizeDeviceCodeNoContent{}, nil
}

func (h *Handler) PollDeviceCode(ctx context.Context, req *oas.DeviceCodePollRequest) (oas.PollDeviceCodeRes, error) {
	status, bundle, err := h.authSvc.PollDeviceCode(ctx, req.DeviceCode)
	if err != nil {
		if errors.Is(err, auth.ErrNotFound) {
			e := errEnv("not_found", "device code not found")
			return (*oas.PollDeviceCodeNotFound)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.PollDeviceCodeInternalServerError)(&e), nil
	}
	res := &oas.DeviceCodePollResponse{
		Status: oas.DeviceCodeStatus(status),
	}
	if bundle != nil {
		res.Auth = oas.NewOptAuthResponse(*toOASAuthResponse(bundle))
	}
	return res, nil
}

func (h *Handler) UpdateProfile(ctx context.Context, req *oas.UpdateProfileRequest, params oas.UpdateProfileParams) (oas.UpdateProfileRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.UpdateProfileUnauthorized)(&e), nil
	}

	arg := gendb.UpdateProfileParams{
		ID:     fromOasUUID(params.ProfileId),
		UserID: claims.UserID,
	}
	if req.Name.Set {
		arg.Name = pgtype.Text{String: req.Name.Value, Valid: true}
	}
	if req.AvatarUrl.Set {
		arg.AvatarUrl = pgtype.Text{String: req.AvatarUrl.Value, Valid: true}
	}
	if req.AccentColor.Set {
		arg.AccentColor = pgtype.Text{String: req.AccentColor.Value, Valid: true}
	}
	if req.Pin.Set {
		if req.Pin.Value == "" {
			arg.ClearPin = true
		} else {
			hash, err := auth.HashSecret(req.Pin.Value)
			if err != nil {
				e := errEnv("internal_error", err.Error())
				return (*oas.UpdateProfileInternalServerError)(&e), nil
			}
			arg.PinHash = pgtype.Text{String: hash, Valid: true}
		}
	}
	if req.IsKids.Set {
		arg.IsKids = pgtype.Bool{Bool: req.IsKids.Value, Valid: true}
	}
	if req.MaxContentRating.Set {
		arg.MaxContentRating = pgtype.Text{String: req.MaxContentRating.Value, Valid: true}
	}
	if req.Preferences.Set {
		b, err := req.Preferences.Value.MarshalJSON()
		if err != nil {
			e := errEnv("invalid_input", err.Error())
			return (*oas.UpdateProfileBadRequest)(&e), nil
		}
		arg.PreferencesJson = b
	}

	p, err := h.queries.UpdateProfile(ctx, arg)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			e := errEnv("not_found", "profile not found")
			return (*oas.UpdateProfileNotFound)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.UpdateProfileInternalServerError)(&e), nil
	}
	out := toOASProfile(p)
	return &out, nil
}

func (h *Handler) LogoutUser(ctx context.Context, req *oas.LogoutRequest) (oas.LogoutUserRes, error) {
	if _, ok := auth.ClaimsFromContext(ctx); !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.LogoutUserUnauthorized)(&e), nil
	}
	if err := h.authSvc.Logout(ctx, req.RefreshToken); err != nil {
		if errors.Is(err, auth.ErrInvalidToken) {
			e := errEnv("invalid_token", err.Error())
			return (*oas.LogoutUserBadRequest)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.LogoutUserInternalServerError)(&e), nil
	}
	return &oas.LogoutUserNoContent{}, nil
}

func (h *Handler) ChangePassword(ctx context.Context, req *oas.ChangePasswordRequest) (oas.ChangePasswordRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.ChangePasswordUnauthorized)(&e), nil
	}
	if err := h.authSvc.ChangePassword(ctx, claims.UserID, req.CurrentPassword, req.NewPassword); err != nil {
		if errors.Is(err, auth.ErrInvalidCredentials) {
			e := errEnv("invalid_credentials", err.Error())
			return (*oas.ChangePasswordBadRequest)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.ChangePasswordInternalServerError)(&e), nil
	}
	return &oas.ChangePasswordNoContent{}, nil
}

func (h *Handler) DeleteProfile(ctx context.Context, params oas.DeleteProfileParams) (oas.DeleteProfileRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.DeleteProfileUnauthorized)(&e), nil
	}
	if err := h.authSvc.DeleteProfile(ctx, claims.UserID, fromOasUUID(params.ProfileId)); err != nil {
		switch {
		case errors.Is(err, auth.ErrLastProfile):
			e := errEnv("last_profile", err.Error())
			return (*oas.DeleteProfileBadRequest)(&e), nil
		case errors.Is(err, auth.ErrNotFound):
			e := errEnv("not_found", "profile not found")
			return (*oas.DeleteProfileNotFound)(&e), nil
		default:
			e := errEnv("internal_error", err.Error())
			return (*oas.DeleteProfileInternalServerError)(&e), nil
		}
	}
	return &oas.DeleteProfileNoContent{}, nil
}
