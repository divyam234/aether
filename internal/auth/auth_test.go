package auth

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func TestHashAndVerifySecret(t *testing.T) {
	hash, err := HashSecret("super-secret-password")
	if err != nil {
		t.Fatalf("HashSecret error: %v", err)
	}
	if !VerifySecret("super-secret-password", hash) {
		t.Fatalf("expected VerifySecret to succeed for matching password")
	}
	if VerifySecret("wrong-password", hash) {
		t.Fatalf("expected VerifySecret to fail for wrong password")
	}
	if VerifySecret("anything", "malformed-hash") {
		t.Fatalf("expected VerifySecret to fail for malformed hash")
	}
}

func TestParseAccessToken(t *testing.T) {
	svc := NewService(nil, "test-secret-key-12345", time.Hour, 24*time.Hour)
	uid := uuid.Must(uuid.NewV7())
	pid := uuid.Must(uuid.NewV7())
	now := time.Now().UTC()

	tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{
		UserID:    uid,
		Role:      "admin",
		ProfileID: &pid,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   uid.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
		},
	}).SignedString([]byte("test-secret-key-12345"))
	if err != nil {
		t.Fatal(err)
	}

	parsed, err := svc.ParseAccessToken(tok)
	if err != nil {
		t.Fatalf("ParseAccessToken failed: %v", err)
	}
	if parsed.UserID != uid || parsed.Role != "admin" || parsed.ProfileID == nil || *parsed.ProfileID != pid {
		t.Fatalf("unexpected parsed claims: %+v", parsed)
	}

	// Tampered secret rejection
	otherSvc := NewService(nil, "different-secret", time.Hour, 24*time.Hour)
	if _, err := otherSvc.ParseAccessToken(tok); err == nil {
		t.Fatalf("expected token signed with different secret to fail")
	}
}
