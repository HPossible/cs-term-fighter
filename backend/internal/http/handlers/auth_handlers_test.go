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
	err         error
}

func (f *fakeSessionStore) Get(_ context.Context, _ string) (*session.UserSession, error) {
	return f.value, f.err
}

func (f *fakeSessionStore) Delete(_ context.Context, token string) error {
	f.deletedKeys = append(f.deletedKeys, token)
	return nil
}

type fakePresenceStore struct {
	updates []struct {
		userID string
		status string
	}
}

func (f *fakePresenceStore) SetStatus(_ context.Context, userID string, status string) error {
	f.updates = append(f.updates, struct {
		userID string
		status string
	}{
		userID: userID,
		status: status,
	})
	return nil
}

func TestAuthHandleMe_Unauthorized(t *testing.T) {
	h := NewAuthHandlers(&fakeSessionStore{}, nil)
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
	presence := &fakePresenceStore{}
	h := NewAuthHandlers(store, presence)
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
	if len(presence.updates) != 1 {
		t.Fatalf("expected presence reset call, got %d", len(presence.updates))
	}
	if presence.updates[0].userID != "u-1" || presence.updates[0].status != presenceStatusOnline {
		t.Fatalf("unexpected presence update: %#v", presence.updates[0])
	}
}

func TestAuthHandleLogout_DeletesSession(t *testing.T) {
	store := &fakeSessionStore{}
	h := NewAuthHandlers(store, nil)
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

func TestAuthHandleMe_SessionValidationFailure(t *testing.T) {
	store := &fakeSessionStore{err: context.DeadlineExceeded}
	h := NewAuthHandlers(store, nil)
	req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	req.AddCookie(&http.Cookie{Name: session.CookieName, Value: "token-1"})
	rec := httptest.NewRecorder()

	wrapped := middleware.AttachSessionUser(store, http.HandlerFunc(h.HandleMe))
	wrapped.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "failed to validate session") {
		t.Fatalf("expected session validation error, got %q", rec.Body.String())
	}
}

func TestAuthHandleLogout_ClearsCookieWithoutExistingSession(t *testing.T) {
	h := NewAuthHandlers(nil, nil)
	req := httptest.NewRequest(http.MethodPost, "/api/auth/logout", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()

	h.HandleLogout(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	res := rec.Result()
	defer res.Body.Close()
	cookies := res.Cookies()
	if len(cookies) == 0 {
		t.Fatalf("expected at least one Set-Cookie header")
	}
	found := false
	for _, cookie := range cookies {
		if cookie.Name != session.CookieName {
			continue
		}
		found = true
		if cookie.Value != "" {
			t.Fatalf("expected cleared cookie value, got %q", cookie.Value)
		}
		if cookie.MaxAge != -1 {
			t.Fatalf("expected max-age=-1, got %d", cookie.MaxAge)
		}
	}
	if !found {
		t.Fatalf("expected %q cookie to be cleared", session.CookieName)
	}
}
