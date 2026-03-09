package auth

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

type googleTokenResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int    `json:"expires_in"`
	Scope       string `json:"scope"`
	IDToken     string `json:"id_token"`
}

func buildGoogleAuthURL(clientID, redirectURI string) string {
	q := url.Values{}
	q.Set("client_id", clientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("response_type", "code")
	q.Set("scope", "openid email profile")
	q.Set("access_type", "offline")
	q.Set("prompt", "consent")
	return "https://accounts.google.com/o/oauth2/v2/auth?" + q.Encode()
}

func exchangeCodeForAccessToken(client *http.Client, code, clientID, clientSecret, redirectURI string) (string, error) {
	form := url.Values{}
	form.Set("code", code)
	form.Set("client_id", clientID)
	form.Set("client_secret", clientSecret)
	form.Set("redirect_uri", redirectURI)
	form.Set("grant_type", "authorization_code")

	tokenResp, err := client.PostForm("https://oauth2.googleapis.com/token", form)
	if err != nil {
		return "", fmt.Errorf("exchange request failed: %w", err)
	}
	defer tokenResp.Body.Close()

	if tokenResp.StatusCode < 200 || tokenResp.StatusCode > 299 {
		body, _ := io.ReadAll(tokenResp.Body)
		return "", fmt.Errorf("exchange response status=%d body=%s", tokenResp.StatusCode, string(body))
	}

	var token googleTokenResponse
	if err := json.NewDecoder(tokenResp.Body).Decode(&token); err != nil {
		return "", fmt.Errorf("decode exchange response failed: %w", err)
	}
	if token.AccessToken == "" {
		return "", fmt.Errorf("exchange response missing access_token")
	}

	return token.AccessToken, nil
}

func getUserInfo(client *http.Client, accessToken string) (map[string]any, error) {
	userReq, err := http.NewRequest(http.MethodGet, "https://openidconnect.googleapis.com/v1/userinfo", nil)
	if err != nil {
		return nil, fmt.Errorf("build userinfo request failed: %w", err)
	}
	userReq.Header.Set("Authorization", "Bearer "+accessToken)

	userResp, err := client.Do(userReq)
	if err != nil {
		return nil, fmt.Errorf("userinfo request failed: %w", err)
	}
	defer userResp.Body.Close()

	if userResp.StatusCode < 200 || userResp.StatusCode > 299 {
		body, _ := io.ReadAll(userResp.Body)
		return nil, fmt.Errorf("userinfo response status=%d body=%s", userResp.StatusCode, string(body))
	}

	var userInfo map[string]any
	if err := json.NewDecoder(userResp.Body).Decode(&userInfo); err != nil {
		return nil, fmt.Errorf("decode userinfo response failed: %w", err)
	}
	return userInfo, nil
}
