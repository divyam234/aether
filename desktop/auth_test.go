package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/divyam234/aether/gen/oas"
	"github.com/egoist/mygo/ui"
)

func TestGeneratedClientRefreshReplaysMutation(t *testing.T) {
	var attempts, refreshes atomic.Int32
	routes := http.NewServeMux()
	routes.HandleFunc("POST /api/v1/auth/password", func(w http.ResponseWriter, r *http.Request) {
		attempt := attempts.Add(1)
		var req oas.ChangePasswordRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.CurrentPassword != "old-password" || req.NewPassword != "new-password" {
			t.Errorf("attempt %d lost password change body: %v", attempt, err)
		}
		want := "Bearer expired"
		if attempt == 2 {
			want = "Bearer fresh"
		}
		if got := r.Header.Get("Authorization"); got != want {
			t.Errorf("attempt %d: unexpected token", attempt)
		}
		if attempt == 1 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	routes.HandleFunc("POST /api/v1/auth/refresh", func(w http.ResponseWriter, r *http.Request) {
		refreshes.Add(1)
		if r.Header.Get("Authorization") != "" {
			t.Error("anonymous refresh inherited access token")
		}
		var req oas.RefreshTokenRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.RefreshToken != "refresh-old" {
			t.Errorf("unexpected refresh request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"accessToken":"fresh","refreshToken":"refresh-rotated","expiresIn":3600,"user":{"id":"00000000-0000-0000-0000-000000000001","username":"admin","email":"admin@example.invalid","role":"admin","createdAt":"2026-01-01T00:00:00Z"}}`))
	})
	srv := httptest.NewServer(routes)
	t.Cleanup(srv.Close)
	base, err := parseServer(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(base, srv.Client(), "")
	a.client, err = oas.NewClient(srv.URL+"/api/v1", a, oas.WithClient(authHTTP{a}))
	if err != nil {
		t.Fatal(err)
	}
	a.setSession(&oas.AuthResponse{AccessToken: "expired", RefreshToken: "refresh-old"})
	if _, err = expect[*oas.ChangePasswordNoContent](a.client.ChangePassword(t.Context(), &oas.ChangePasswordRequest{CurrentPassword: "old-password", NewPassword: "new-password"})); err != nil {
		t.Fatal(err)
	}
	current, _ := a.credentials()
	if attempts.Load() != 2 || refreshes.Load() != 1 || current.RefreshToken != "refresh-rotated" {
		t.Fatalf("attempts=%d refreshes=%d rotated=%t", attempts.Load(), refreshes.Load(), current.RefreshToken == "refresh-rotated")
	}
}

func TestNativeAuthModes(t *testing.T) {
	base, err := parseServer("https://aether.example.invalid")
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(newApp(base, http.DefaultClient, "").view, 1100, 700)
	t.Cleanup(tt.Close)
	if _, ok := tt.Find("Password"); !ok {
		t.Fatalf("sign-in form not visible: %v", tt.Texts())
	}
	if err := tt.Click("Register"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("Email"); !ok {
		t.Fatalf("registration form not visible: %v", tt.Texts())
	}
	if err := tt.Click("Link device"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Generate pairing code") {
		t.Fatalf("device flow not visible: %v", tt.Texts())
	}
	if _, ok := tt.Find("Password"); ok {
		t.Fatal("password form still mounted on device page")
	}
}
