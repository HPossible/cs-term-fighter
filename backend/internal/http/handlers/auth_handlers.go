package handlers

import (
	"context"
	"net/http"
	"os"

	"cs-term-fighter/backend/internal/http/middleware"
	"cs-term-fighter/backend/internal/session"
)

type SessionDeleteStore interface {
	Delete(ctx context.Context, token string) error
}

type AuthHandlers struct {
	sessionStore SessionDeleteStore
}

func NewAuthHandlers(sessionStore SessionDeleteStore) *AuthHandlers {
	return &AuthHandlers{sessionStore: sessionStore}
}

func (h *AuthHandlers) HandleMe(w http.ResponseWriter, r *http.Request) {
	user, err := middleware.RequireAuthenticatedUser(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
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

	http.SetCookie(w, &http.Cookie{
		Name:     session.CookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   os.Getenv("COOKIE_SECURE") == "true",
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})

	writeJSON(w, http.StatusOK, map[string]string{
		"status": "ok",
	})
}
