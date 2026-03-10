package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"cs-term-fighter/backend/internal/http/middleware"
	"cs-term-fighter/backend/internal/session"
)

type fakeSessionStore struct {
	value       *session.UserSession
	deletedKeys []string
}

func (f *fakeSessionStore) Get(_ context.Context, _ string) (*session.UserSession, error) {
	return f.value, nil
}

func (f *fakeSessionStore) Delete(_ context.Context, token string) error {
	f.deletedKeys = append(f.deletedKeys, token)
	return nil
}

func TestAuthHandleMe_Unauthorized(t *testing.T) {
	h := NewAuthHandlers(&fakeSessionStore{})
	req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	rec := httptest.NewRecorder()

	h.HandleMe(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestAuthHandleMe_Authorized(t *testing.T) {
	store := &fakeSessionStore{
		value: &session.UserSession{
			UserID:    "u-1",
			Username:  "alice",
			Email:     "alice@example.com",
			AvatarURL: "https://example.com/a.png",
		},
	}
	h := NewAuthHandlers(store)
	req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	req.AddCookie(&http.Cookie{Name: session.CookieName, Value: "token-1"})
	rec := httptest.NewRecorder()

	wrapped := middleware.AttachSessionUser(store, http.HandlerFunc(h.HandleMe))
	wrapped.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"userId":"u-1"`) {
		t.Fatalf("expected user id in response, got %s", body)
	}
}

func TestAuthHandleLogout_DeletesSession(t *testing.T) {
	store := &fakeSessionStore{}
	h := NewAuthHandlers(store)
	req := httptest.NewRequest(http.MethodPost, "/api/auth/logout", strings.NewReader(`{}`))
	req.AddCookie(&http.Cookie{Name: session.CookieName, Value: "token-1"})
	rec := httptest.NewRecorder()

	h.HandleLogout(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if len(store.deletedKeys) != 1 || store.deletedKeys[0] != "token-1" {
		t.Fatalf("expected deleted token, got %#v", store.deletedKeys)
	}
}
