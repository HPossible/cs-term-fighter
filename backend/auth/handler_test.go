package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"cs-term-fighter/backend/internal/session"
	pgstore "cs-term-fighter/backend/internal/store/postgres"
)

type noopSessionStore struct{}

func (noopSessionStore) Save(context.Context, string, session.UserSession, time.Duration) error {
	return nil
}

func (noopSessionStore) Get(context.Context, string) (*session.UserSession, error) {
	return nil, nil
}

func (noopSessionStore) Delete(context.Context, string) error {
	return nil
}

func TestHandleGoogleLogin_MissingConfig(t *testing.T) {
	t.Setenv("GOOGLE_CLIENT_ID", "")
	t.Setenv("GOOGLE_REDIRECT_URL", "")

	h := NewHandlers(nil, nil, 0)
	req := httptest.NewRequest(http.MethodGet, "/auth/google", nil)
	rec := httptest.NewRecorder()

	h.HandleGoogleLogin(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "google oauth not configured") {
		t.Fatalf("expected missing config message, got %q", rec.Body.String())
	}
}

func TestHandleGoogleLogin_RedirectsToGoogle(t *testing.T) {
	t.Setenv("GOOGLE_CLIENT_ID", "client-123")
	t.Setenv("GOOGLE_REDIRECT_URL", "http://localhost:3001/auth/google/callback")

	h := NewHandlers(nil, nil, 0)
	req := httptest.NewRequest(http.MethodGet, "/auth/google", nil)
	rec := httptest.NewRecorder()

	h.HandleGoogleLogin(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("expected 302, got %d", rec.Code)
	}

	location := rec.Header().Get("Location")
	parsed, err := url.Parse(location)
	if err != nil {
		t.Fatalf("expected valid redirect URL, got error: %v", err)
	}

	if parsed.Host != "accounts.google.com" {
		t.Fatalf("expected google host, got %q", parsed.Host)
	}

	query := parsed.Query()
	if query.Get("client_id") != "client-123" {
		t.Fatalf("expected client_id, got %q", query.Get("client_id"))
	}
	if query.Get("redirect_uri") != "http://localhost:3001/auth/google/callback" {
		t.Fatalf("expected redirect_uri, got %q", query.Get("redirect_uri"))
	}
	if query.Get("response_type") != "code" {
		t.Fatalf("expected response_type=code, got %q", query.Get("response_type"))
	}
	if query.Get("scope") != "openid email profile" {
		t.Fatalf("expected scope, got %q", query.Get("scope"))
	}
	if query.Get("access_type") != "offline" {
		t.Fatalf("expected access_type=offline, got %q", query.Get("access_type"))
	}
	if query.Get("prompt") != "consent" {
		t.Fatalf("expected prompt=consent, got %q", query.Get("prompt"))
	}
}

func TestHandleGoogleCallback_BackendNotInitialized(t *testing.T) {
	h := NewHandlers(nil, nil, 0)
	req := httptest.NewRequest(http.MethodGet, "/auth/google/callback?code=abc", nil)
	rec := httptest.NewRecorder()

	h.HandleGoogleCallback(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "auth backend not initialized") {
		t.Fatalf("expected backend init error, got %q", rec.Body.String())
	}
}

func TestHandleGoogleCallback_OAuthError(t *testing.T) {
	h := &Handlers{
		Users:      &pgstore.UserRepo{},
		Sessions:   noopSessionStore{},
		SessionTTL: time.Hour,
	}
	req := httptest.NewRequest(http.MethodGet, "/auth/google/callback?error=access_denied", nil)
	rec := httptest.NewRecorder()

	h.HandleGoogleCallback(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "google oauth error: access_denied") {
		t.Fatalf("expected oauth error message, got %q", rec.Body.String())
	}
}

func TestHandleGoogleCallback_MissingCode(t *testing.T) {
	h := &Handlers{
		Users:      &pgstore.UserRepo{},
		Sessions:   noopSessionStore{},
		SessionTTL: time.Hour,
	}
	req := httptest.NewRequest(http.MethodGet, "/auth/google/callback", nil)
	rec := httptest.NewRecorder()

	h.HandleGoogleCallback(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "missing authorization code") {
		t.Fatalf("expected missing code message, got %q", rec.Body.String())
	}
}

func TestHandleGoogleCallback_MissingOAuthConfig(t *testing.T) {
	t.Setenv("GOOGLE_CLIENT_ID", "")
	t.Setenv("GOOGLE_CLIENT_SECRET", "")
	t.Setenv("GOOGLE_REDIRECT_URL", "")

	h := &Handlers{
		Users:      &pgstore.UserRepo{},
		Sessions:   noopSessionStore{},
		SessionTTL: time.Hour,
	}
	req := httptest.NewRequest(http.MethodGet, "/auth/google/callback?code=abc", nil)
	rec := httptest.NewRecorder()

	h.HandleGoogleCallback(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "google oauth not configured") {
		t.Fatalf("expected missing config message, got %q", rec.Body.String())
	}
}

func TestNewHandlers_DefaultSessionTTL(t *testing.T) {
	h := NewHandlers(nil, nil, 0)
	if h.SessionTTL != 24*time.Hour {
		t.Fatalf("expected default session ttl 24h, got %v", h.SessionTTL)
	}
}
