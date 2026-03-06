package auth

import (
	"encoding/json"
	"net/http"
	"os"
	"time"
)

func HandleGoogleLogin(w http.ResponseWriter, r *http.Request) {
	clientID := os.Getenv("GOOGLE_CLIENT_ID")
	redirectURI := os.Getenv("GOOGLE_REDIRECT_URL")
	if clientID == "" || redirectURI == "" {
		http.Error(w, "google oauth not configured", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, buildGoogleAuthURL(clientID, redirectURI), http.StatusFound)
}

func HandleGoogleCallback(w http.ResponseWriter, r *http.Request) {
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

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"message":   "google oauth callback handled",
		"user_info": userInfo,
	})
}
