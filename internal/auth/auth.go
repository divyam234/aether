package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/crypto/argon2"

	gendb "github.com/divyam234/aether/gen/db"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrUserExists         = errors.New("username or email already exists")
	ErrInvalidToken       = errors.New("invalid or expired token")
	ErrInvalidPIN         = errors.New("invalid profile PIN")
	ErrNotFound           = errors.New("not found")
	ErrDeviceCodeExpired  = errors.New("device code expired")
	ErrRegistrationClosed = errors.New("registration is closed")
	ErrForbidden          = errors.New("forbidden")
	ErrLastProfile        = errors.New("cannot delete the last profile")
)

type Claims struct {
	UserID    uuid.UUID  `json:"uid"`
	Role      string     `json:"role"`
	ProfileID *uuid.UUID `json:"pid,omitempty"`
	jwt.RegisteredClaims
}

type ctxKey struct{}

func WithClaims(ctx context.Context, c *Claims) context.Context {
	return context.WithValue(ctx, ctxKey{}, c)
}

func ClaimsFromContext(ctx context.Context) (*Claims, bool) {
	c, ok := ctx.Value(ctxKey{}).(*Claims)
	return c, ok && c != nil
}

type AuthBundle struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    int64
	User         gendb.User
	Profile      *gendb.Profile
}

type Service struct {
	queries         *gendb.Queries
	jwtSecret       []byte
	accessTokenTTL  time.Duration
	refreshTokenTTL time.Duration
	allowRegistration bool
}

func NewService(queries *gendb.Queries, jwtSecret string, accessTTL, refreshTTL time.Duration) *Service {
	if accessTTL <= 0 {
		accessTTL = time.Hour
	}
	if refreshTTL <= 0 {
		refreshTTL = 30 * 24 * time.Hour
	}
	return &Service{
		queries:         queries,
		jwtSecret:       []byte(jwtSecret),
		accessTokenTTL:  accessTTL,
		refreshTokenTTL: refreshTTL,
	}
}

func (s *Service) SetAllowRegistration(allow bool) {
	s.allowRegistration = allow
}

func HashSecret(plain string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	hash := argon2.IDKey([]byte(plain), salt, 2, 64*1024, 2, 32)
	return fmt.Sprintf("argon2id$%s$%s", base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(hash)), nil
}

func VerifySecret(plain, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 3 || parts[0] != "argon2id" {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[1])
	if err != nil {
		return false
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil {
		return false
	}
	actual := argon2.IDKey([]byte(plain), salt, 2, 64*1024, 2, uint32(len(expected)))
	return subtle.ConstantTimeCompare(actual, expected) == 1
}

func (s *Service) Register(ctx context.Context, username, email, password string) (*AuthBundle, error) {
	username = strings.TrimSpace(username)
	email = strings.TrimSpace(strings.ToLower(email))
	if username == "" || email == "" || len(password) < 6 {
		return nil, fmt.Errorf("%w: username, email, and password (>=6 chars) required", ErrInvalidCredentials)
	}

	if _, err := s.queries.GetUserByUsername(ctx, username); err == nil {
		return nil, ErrUserExists
	}
	if _, err := s.queries.GetUserByEmail(ctx, email); err == nil {
		return nil, ErrUserExists
	}

	count, err := s.queries.CountUsers(ctx)
	if err != nil {
		return nil, err
	}
	role := "member"
	if count == 0 {
		role = "admin"
	} else if !s.allowRegistration {
		return nil, ErrRegistrationClosed
	}

	pwHash, err := HashSecret(password)
	if err != nil {
		return nil, err
	}

	userID, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	user, err := s.queries.CreateUser(ctx, gendb.CreateUserParams{
		ID:           userID,
		Username:     username,
		Email:        email,
		PasswordHash: pwHash,
		Role:         role,
	})
	if err != nil {
		return nil, err
	}

	// Create default profile + Watchlist collection for the new user.
	profileID, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	profile, err := s.queries.CreateProfile(ctx, gendb.CreateProfileParams{
		ID:          profileID,
		UserID:      user.ID,
		Name:        username,
		AccentColor: "oklch(1 0 0)",
		IsKids:      false,
	})
	if err != nil {
		return nil, err
	}

	watchlistID, err := uuid.NewV7()
	if err == nil {
		_, _ = s.queries.CreateCollection(ctx, gendb.CreateCollectionParams{
			ID:        watchlistID,
			ProfileID: profile.ID,
			Name:      "Watchlist",
			Kind:      "watchlist",
			RulesJson: []byte(`{}`),
		})
	}

	return s.issueTokens(ctx, user, &profile)
}

func (s *Service) Login(ctx context.Context, username, password string) (*AuthBundle, error) {
	user, err := s.queries.GetUserByUsername(ctx, strings.TrimSpace(username))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrInvalidCredentials
		}
		return nil, err
	}
	if !VerifySecret(password, user.PasswordHash) {
		return nil, ErrInvalidCredentials
	}

	profiles, err := s.queries.ListProfilesByUser(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	var active *gendb.Profile
	for i := range profiles {
		if !profiles[i].PinHash.Valid {
			active = &profiles[i]
			break
		}
	}
	if active == nil && len(profiles) > 0 {
		active = &profiles[0]
	}
	return s.issueTokens(ctx, user, active)
}

func (s *Service) Refresh(ctx context.Context, refreshToken string) (*AuthBundle, error) {
	hash := sha256Hex(refreshToken)
	row, err := s.queries.GetRefreshTokenByHash(ctx, hash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrInvalidToken
		}
		return nil, err
	}
	if err := s.queries.RevokeRefreshToken(ctx, row.ID); err != nil {
		return nil, err
	}
	user, err := s.queries.GetUserByID(ctx, row.UserID)
	if err != nil {
		return nil, err
	}
	var profile *gendb.Profile
	if row.ProfileID.Valid {
		p, err := s.queries.GetProfileByID(ctx, row.ProfileID.UUID)
		if err == nil {
			profile = &p
		}
	}
	return s.issueTokens(ctx, user, profile)
}

func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	refreshToken = strings.TrimSpace(refreshToken)
	if refreshToken == "" {
		return ErrInvalidToken
	}
	return s.queries.RevokeRefreshTokenByHash(ctx, sha256Hex(refreshToken))
}

func (s *Service) ChangePassword(ctx context.Context, userID uuid.UUID, currentPassword, newPassword string) error {
	if len(newPassword) < 6 {
		return fmt.Errorf("%w: new password (>=6 chars) required", ErrInvalidCredentials)
	}
	user, err := s.queries.GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if !VerifySecret(currentPassword, user.PasswordHash) {
		return ErrInvalidCredentials
	}
	pwHash, err := HashSecret(newPassword)
	if err != nil {
		return err
	}
	if err := s.queries.UpdateUserPassword(ctx, gendb.UpdateUserPasswordParams{
		ID:           userID,
		PasswordHash: pwHash,
	}); err != nil {
		return err
	}
	_ = s.queries.RevokeAllUserRefreshTokens(ctx, userID)
	return nil
}

func (s *Service) DeleteProfile(ctx context.Context, userID, profileID uuid.UUID) error {
	profiles, err := s.queries.ListProfilesByUser(ctx, userID)
	if err != nil {
		return err
	}
	found := false
	for _, p := range profiles {
		if p.ID == profileID {
			found = true
			break
		}
	}
	if !found {
		return ErrNotFound
	}
	if len(profiles) <= 1 {
		return ErrLastProfile
	}
	rows, err := s.queries.DeleteProfile(ctx, gendb.DeleteProfileParams{
		ID:     profileID,
		UserID: userID,
	})
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Service) CreateProfile(ctx context.Context, userID uuid.UUID, name, avatarURL, accentColor, pin string, isKids bool) (gendb.Profile, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return gendb.Profile{}, fmt.Errorf("%w: profile name required", ErrInvalidCredentials)
	}
	if accentColor == "" {
		accentColor = "oklch(1 0 0)"
	}
	var pinHash pgtype.Text
	if pin != "" {
		h, err := HashSecret(pin)
		if err != nil {
			return gendb.Profile{}, err
		}
		pinHash = pgtype.Text{String: h, Valid: true}
	}
	var avatar pgtype.Text
	if avatarURL != "" {
		avatar = pgtype.Text{String: avatarURL, Valid: true}
	}
	profileID, err := uuid.NewV7()
	if err != nil {
		return gendb.Profile{}, err
	}
	profile, err := s.queries.CreateProfile(ctx, gendb.CreateProfileParams{
		ID:          profileID,
		UserID:      userID,
		Name:        name,
		AvatarUrl:   avatar,
		AccentColor: accentColor,
		PinHash:     pinHash,
		IsKids:      isKids,
	})
	if err != nil {
		return gendb.Profile{}, err
	}
	if wlID, err := uuid.NewV7(); err == nil {
		_, _ = s.queries.CreateCollection(ctx, gendb.CreateCollectionParams{
			ID:        wlID,
			ProfileID: profile.ID,
			Name:      "Watchlist",
			Kind:      "watchlist",
			RulesJson: []byte(`{}`),
		})
	}
	return profile, nil
}

func (s *Service) SelectProfile(ctx context.Context, userID, profileID uuid.UUID, pin string) (*AuthBundle, error) {
	profile, err := s.queries.GetProfileByID(ctx, profileID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if profile.UserID != userID {
		return nil, ErrNotFound
	}
	if profile.PinHash.Valid {
		if !VerifySecret(pin, profile.PinHash.String) {
			return nil, ErrInvalidPIN
		}
	}
	user, err := s.queries.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.issueTokens(ctx, user, &profile)
}

// StartDeviceCode initiates the 4-digit TV 10-ft Device Code Flow.
func (s *Service) StartDeviceCode(ctx context.Context, deviceName string) (gendb.DeviceCode, error) {
	_ = s.queries.ExpireStaleDeviceCodes(ctx)
	deviceCode, err := randomHex(24)
	if err != nil {
		return gendb.DeviceCode{}, err
	}
	userCode, err := randomFourDigits()
	if err != nil {
		return gendb.DeviceCode{}, err
	}
	return s.queries.CreateDeviceCode(ctx, gendb.CreateDeviceCodeParams{
		DeviceCode: deviceCode,
		UserCode:   userCode,
		DeviceName: strings.TrimSpace(deviceName),
		ExpiresAt:  pgtype.Timestamptz{Time: time.Now().Add(10 * time.Minute), Valid: true},
	})
}

func (s *Service) AuthorizeDeviceCode(ctx context.Context, userCode string, userID uuid.UUID, profileID *uuid.UUID) error {
	var pid uuid.NullUUID
	if profileID != nil {
		p, err := s.queries.GetProfileByID(ctx, *profileID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrForbidden
			}
			return err
		}
		if p.UserID != userID {
			return ErrForbidden
		}
		pid = uuid.NullUUID{UUID: *profileID, Valid: true}
	}
	_, err := s.queries.AuthorizeDeviceCode(ctx, gendb.AuthorizeDeviceCodeParams{
		UserCode:  strings.TrimSpace(userCode),
		UserID:    uuid.NullUUID{UUID: userID, Valid: true},
		ProfileID: pid,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func (s *Service) PollDeviceCode(ctx context.Context, deviceCode string) (string, *AuthBundle, error) {
	dc, err := s.queries.GetDeviceCode(ctx, deviceCode)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil, ErrNotFound
		}
		return "", nil, err
	}
	if dc.Status == "pending" && dc.ExpiresAt.Valid && time.Now().After(dc.ExpiresAt.Time) {
		return "expired", nil, nil
	}
	if dc.Status != "authorized" || !dc.UserID.Valid {
		return dc.Status, nil, nil
	}
	user, err := s.queries.GetUserByID(ctx, dc.UserID.UUID)
	if err != nil {
		return "", nil, err
	}
	var profile *gendb.Profile
	if dc.ProfileID.Valid {
		p, err := s.queries.GetProfileByID(ctx, dc.ProfileID.UUID)
		if err == nil {
			profile = &p
		}
	}
	bundle, err := s.issueTokens(ctx, user, profile)
	if err != nil {
		return "", nil, err
	}
	_ = s.queries.ConsumeDeviceCode(ctx, deviceCode)
	return "authorized", bundle, nil
}

func (s *Service) ParseAccessToken(tokenStr string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, ErrInvalidToken
		}
		return s.jwtSecret, nil
	})
	if err != nil || !token.Valid {
		return nil, ErrInvalidToken
	}
	claims, ok := token.Claims.(*Claims)
	if !ok {
		return nil, ErrInvalidToken
	}
	return claims, nil
}

func (s *Service) issueTokens(ctx context.Context, user gendb.User, profile *gendb.Profile) (*AuthBundle, error) {
	now := time.Now().UTC()
	var pid *uuid.UUID
	var nullPID uuid.NullUUID
	if profile != nil {
		p := profile.ID
		pid = &p
		nullPID = uuid.NullUUID{UUID: p, Valid: true}
	}

	claims := Claims{
		UserID:    user.ID,
		Role:      user.Role,
		ProfileID: pid,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   user.ID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(s.accessTokenTTL)),
		},
	}
	accessTok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.jwtSecret)
	if err != nil {
		return nil, err
	}

	rawRefresh, err := randomHex(32)
	if err != nil {
		return nil, err
	}
	rtID, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	if _, err := s.queries.CreateRefreshToken(ctx, gendb.CreateRefreshTokenParams{
		ID:        rtID,
		UserID:    user.ID,
		ProfileID: nullPID,
		TokenHash: sha256Hex(rawRefresh),
		ExpiresAt: pgtype.Timestamptz{Time: now.Add(s.refreshTokenTTL), Valid: true},
	}); err != nil {
		return nil, err
	}

	return &AuthBundle{
		AccessToken:  accessTok,
		RefreshToken: rawRefresh,
		ExpiresIn:    int64(s.accessTokenTTL.Seconds()),
		User:         user,
		Profile:      profile,
	}, nil
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func randomHex(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func randomFourDigits() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(10000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%04d", n.Int64()), nil
}
