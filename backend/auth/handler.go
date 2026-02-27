package auth

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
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

	q := url.Values{}
	q.Set("client_id", clientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("response_type", "code")
	q.Set("scope", "openid email profile")
	q.Set("access_type", "offline")
	q.Set("prompt", "consent")

	http.Redirect(w, r, "https://accounts.google.com/o/oauth2/v2/auth?"+q.Encode(), http.StatusFound)
}

type googleTokenResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int    `json:"expires_in"`
	Scope       string `json:"scope"`
	IDToken     string `json:"id_token"`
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

	form := url.Values{}
	form.Set("code", code)
	form.Set("client_id", clientID)
	form.Set("client_secret", clientSecret)
	form.Set("redirect_uri", redirectURI)
	form.Set("grant_type", "authorization_code")

	client := &http.Client{Timeout: 15 * time.Second}
	tokenResp, err := client.PostForm("https://oauth2.googleapis.com/token", form)
	if err != nil {
		http.Error(w, "failed to exchange code for token", http.StatusBadGateway)
		return
	}
	defer tokenResp.Body.Close()

	if tokenResp.StatusCode < 200 || tokenResp.StatusCode > 299 {
		body, _ := io.ReadAll(tokenResp.Body)
		http.Error(w, fmt.Sprintf("token exchange failed: %s", string(body)), http.StatusBadGateway)
		return
	}

	var token googleTokenResponse
	if err := json.NewDecoder(tokenResp.Body).Decode(&token); err != nil {
		http.Error(w, "failed to parse token response", http.StatusBadGateway)
		return
	}
	if token.AccessToken == "" {
		http.Error(w, "missing access token in response", http.StatusBadGateway)
		return
	}

	userReq, err := http.NewRequest(http.MethodGet, "https://openidconnect.googleapis.com/v1/userinfo", nil)
	if err != nil {
		http.Error(w, "failed to build user info request", http.StatusInternalServerError)
		return
	}
	userReq.Header.Set("Authorization", "Bearer "+token.AccessToken)

	userResp, err := client.Do(userReq)
	if err != nil {
		http.Error(w, "failed to fetch user info", http.StatusBadGateway)
		return
	}
	defer userResp.Body.Close()

	if userResp.StatusCode < 200 || userResp.StatusCode > 299 {
		body, _ := io.ReadAll(userResp.Body)
		http.Error(w, fmt.Sprintf("userinfo request failed: %s", string(body)), http.StatusBadGateway)
		return
	}

	var userInfo map[string]any
	if err := json.NewDecoder(userResp.Body).Decode(&userInfo); err != nil {
		http.Error(w, "failed to parse user info", http.StatusBadGateway)
		return
	}

	userInfoJSON, _ := json.Marshal(userInfo)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"message":   "google oauth callback handled",
		"user_info": userInfo,
	})
}
