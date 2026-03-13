package handlers

import (
	"context"
	"log"
	"net/http"

	"cs-term-fighter/backend/internal/http/middleware"
	"cs-term-fighter/backend/internal/session"
)

type SessionDeleteStore interface {
	Delete(ctx context.Context, token string) error
}

type PresenceStatusStore interface {
	SetStatus(ctx context.Context, userID string, status string) error
}

const presenceStatusOnline = "ONLINE"

type AuthHandlers struct {
	sessionStore  SessionDeleteStore
	presenceStore PresenceStatusStore
}

func NewAuthHandlers(sessionStore SessionDeleteStore, presenceStore PresenceStatusStore) *AuthHandlers {
	return &AuthHandlers{
		sessionStore:  sessionStore,
		presenceStore: presenceStore,
	}
}

func (h *AuthHandlers) HandleMe(w http.ResponseWriter, r *http.Request) {
	user, err := middleware.RequireAuthenticatedUser(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	if h.presenceStore != nil {
		if err := h.presenceStore.SetStatus(r.Context(), user.UserID, presenceStatusOnline); err != nil {
			log.Printf("auth me presence reset failed for user %s: %v", user.UserID, err)
		}
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"userId":    user.UserID,
		"username":  user.Username,
		"email":     user.Email,
		"avatarUrl": user.AvatarURL,
	})
}

func (h *AuthHandlers) HandleLogout(w http.ResponseWriter, r *http.Request) {
	if h.sessionStore != nil {
		if cookie, err := r.Cookie(session.CookieName); err == nil && cookie != nil && cookie.Value != "" {
			_ = h.sessionStore.Delete(r.Context(), cookie.Value)
		}
	}

	secureCookie := session.CookieSecureFromEnv()
	sameSitePolicy := session.CookieSameSiteFromEnv()
	if sameSitePolicy == http.SameSiteNoneMode {
		secureCookie = true
	}

	http.SetCookie(w, &http.Cookie{
		Name:     session.CookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   secureCookie,
		SameSite: sameSitePolicy,
		MaxAge:   -1,
	})

	writeJSON(w, http.StatusOK, map[string]string{
		"status": "ok",
	})
}
