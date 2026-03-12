package auth

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"time"

	"cs-term-fighter/backend/internal/session"
	pgstore "cs-term-fighter/backend/internal/store/postgres"
)

type Handlers struct {
	Users      *pgstore.UserRepo
	Sessions   session.Store
	SessionTTL time.Duration
}

func NewHandlers(users *pgstore.UserRepo, sessions session.Store, sessionTTL time.Duration) *Handlers {
	if sessionTTL <= 0 {
		sessionTTL = 24 * time.Hour
	}
	return &Handlers{
		Users:      users,
		Sessions:   sessions,
		SessionTTL: sessionTTL,
	}
}

func (h *Handlers) HandleGoogleLogin(w http.ResponseWriter, r *http.Request) {
	clientID := os.Getenv("GOOGLE_CLIENT_ID")
	redirectURI := os.Getenv("GOOGLE_REDIRECT_URL")
	if clientID == "" || redirectURI == "" {
		http.Error(w, "google oauth not configured", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, buildGoogleAuthURL(clientID, redirectURI), http.StatusFound)
}

func (h *Handlers) HandleGoogleCallback(w http.ResponseWriter, r *http.Request) {
	if h.Users == nil || h.Sessions == nil {
		http.Error(w, "auth backend not initialized", http.StatusInternalServerError)
		return
	}

	if oauthErr := r.URL.Query().Get("error"); oauthErr != "" {
		http.Error(w, "google oauth error: "+oauthErr, http.StatusBadRequest)
		return
	}

	code := r.URL.Query().Get("code")
	if code == "" {
		http.Error(w, "missing authorization code", http.StatusBadRequest)
		return
	}

	clientID := os.Getenv("GOOGLE_CLIENT_ID")
	clientSecret := os.Getenv("GOOGLE_CLIENT_SECRET")
	redirectURI := os.Getenv("GOOGLE_REDIRECT_URL")
	if clientID == "" || clientSecret == "" || redirectURI == "" {
		http.Error(w, "google oauth not configured", http.StatusInternalServerError)
		return
	}

	client := &http.Client{Timeout: 15 * time.Second}
	accessToken, err := exchangeCodeForAccessToken(client, code, clientID, clientSecret, redirectURI)
	if err != nil {
		http.Error(w, "failed to exchange code for token", http.StatusBadGateway)
		return
	}

	userInfo, err := getUserInfo(client, accessToken)
	if err != nil {
		http.Error(w, "failed to fetch user info", http.StatusBadGateway)
		return
	}
	if _, err := json.Marshal(userInfo); err != nil {
		http.Error(w, "failed to process user info", http.StatusBadGateway)
		return
	}

	subject := strings.TrimSpace(stringValue(userInfo, "sub"))
	if subject == "" {
		http.Error(w, "google user info missing subject", http.StatusBadGateway)
		return
	}
	email := strings.TrimSpace(stringValue(userInfo, "email"))
	name := strings.TrimSpace(stringValue(userInfo, "name"))
	picture := strings.TrimSpace(stringValue(userInfo, "picture"))

	user, err := h.Users.UpsertGoogleUser(r.Context(), subject, email, name, picture)
	if err != nil {
		http.Error(w, "failed to upsert user", http.StatusBadGateway)
		return
	}
	if err := h.Users.EnsureStarterRoster(r.Context(), user.UserID, 3); err != nil {
		http.Error(w, "failed to provision starter terms", http.StatusInternalServerError)
		return
	}

	sessionToken, err := generateOpaqueSessionToken()
	if err != nil {
		http.Error(w, "failed to generate session token", http.StatusInternalServerError)
		return
	}
	if err := h.Sessions.Save(r.Context(), sessionToken, session.UserSession{
		UserID:    user.UserID,
		Username:  user.Username,
		Email:     user.Email,
		AvatarURL: user.AvatarURL,
	}, h.SessionTTL); err != nil {
		http.Error(w, "failed to persist session", http.StatusInternalServerError)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     session.CookieName,
		Value:    sessionToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   os.Getenv("COOKIE_SECURE") == "true",
		SameSite: parseSameSite(os.Getenv("COOKIE_SAME_SITE")),
		MaxAge:   int(h.SessionTTL.Seconds()),
	})

	origin := os.Getenv("FRONTEND_ORIGIN")
	if origin == "" {
		origin = "http://localhost:5173"
	}
	successURL := origin + "/world"

	http.Redirect(w, r, successURL, http.StatusFound)
}

func stringValue(payload map[string]any, key string) string {
	value, ok := payload[key]
	if !ok {
		return ""
	}
	typed, ok := value.(string)
	if !ok {
		return ""
	}
	return typed
}

func generateOpaqueSessionToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func parseSameSite(raw string) http.SameSite {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "none":
		return http.SameSiteNoneMode
	case "strict":
		return http.SameSiteStrictMode
	default:
		return http.SameSiteLaxMode
	}
}
