package auth

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"time"

	dbuser "cs-term-fighter/backend/db/user"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	DB *pgxpool.Pool
}

func HandleGoogleLogin(w http.ResponseWriter, r *http.Request) {
	clientID := os.Getenv("GOOGLE_CLIENT_ID")
	redirectURI := os.Getenv("GOOGLE_REDIRECT_URL")
	if clientID == "" || redirectURI == "" {
		http.Error(w, "google oauth not configured", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, buildGoogleAuthURL(clientID, redirectURI), http.StatusFound)
}

func (h *Handler) HandleGoogleCallback(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.DB == nil {
		http.Error(w, "database not configured", http.StatusInternalServerError)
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

	displayName, _ := userInfo["name"].(string)
	email, _ := userInfo["email"].(string)
	externalAuthID, _ := userInfo["sub"].(string)
	profileImageURL, _ := userInfo["picture"].(string)

	ctx := r.Context()
	userID, err := dbuser.InsertUser(ctx, h.DB, displayName, email, externalAuthID, profileImageURL)
	if err != nil {
		http.Error(w, "failed to insert user", http.StatusInternalServerError)
		return
	}

	sessionToken, err := generateOpaqueSessionToken()
	if err != nil {
		http.Error(w, "failed to generate session token", http.StatusInternalServerError)
		return
	}
	sessionTTL := 24 * time.Hour
	if err := dbuser.AddSessionID(ctx, h.DB, userID, sessionToken, sessionTTL); err != nil {
		http.Error(w, "failed to create session", http.StatusInternalServerError)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "session_token",
		Value:    sessionToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   os.Getenv("COOKIE_SECURE") == "true",
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(sessionTTL.Seconds()),
	})

	origin := os.Getenv("FRONTEND_ORIGIN")
	if origin == "" {
		origin = "http://localhost:5173"
	}
	successURL := origin + "/world"

	http.Redirect(w, r, successURL, http.StatusFound)
}

func (h *Handler) HandleSessionCheck(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.DB == nil {
		http.Error(w, "database not configured", http.StatusInternalServerError)
		return
	}

	cookie, err := r.Cookie("session_token")
	if err != nil || cookie.Value == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	userID, ok, err := dbuser.ValidateSessionID(r.Context(), h.DB, cookie.Value)
	if err != nil {
		http.Error(w, "failed to validate session", http.StatusInternalServerError)
		return
	}
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"userId": userID,
	})
}

func generateOpaqueSessionToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
