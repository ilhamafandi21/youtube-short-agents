package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const youtubeOAuthScopes = "https://www.googleapis.com/auth/youtube.upload https://www.googleapis.com/auth/youtube.readonly https://www.googleapis.com/auth/yt-analytics.readonly"

type googleTokenPayload struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	Scope        string `json:"scope"`
	ExpiresIn    int64  `json:"expires_in"`
	IDToken      string `json:"id_token"`
}

type googleChannelPayload struct {
	Items []struct {
		ID      string `json:"id"`
		Snippet struct {
			Title string `json:"title"`
		} `json:"snippet"`
	} `json:"items"`
}

func (s *server) startYouTubeOAuth(w http.ResponseWriter, r *http.Request) {
	if s.oauthClientID == "" || s.oauthClientSecret == "" || s.oauthRedirectURL == "" {
		writeError(w, http.StatusServiceUnavailable, "Google OAuth belum dikonfigurasi pada server")
		return
	}
	var channelID, workspaceID, workspaceStatus string
	err := s.db.QueryRow(r.Context(), "SELECT id::text, COALESCE(engine_workspace_id,''), engine_workspace_status FROM channels WHERE id=$1",
		r.PathValue("id")).Scan(&channelID, &workspaceID, &workspaceStatus)
	if err != nil {
		writeError(w, http.StatusNotFound, "channel tidak ditemukan")
		return
	}
	if workspaceID == "" || workspaceStatus != "ready" || s.engine == nil || !s.engine.enabled() {
		writeError(w, http.StatusConflict, "workspace engine channel belum siap")
		return
	}
	if err := s.engine.configureWorkspaceYouTube(r.Context(), workspaceID, s.oauthClientID, s.oauthClientSecret, s.oauthRedirectURL, s.localAIBaseURL, s.localAIModel, s.localTTSURL, s.localTTSVoice, s.localTTSModel); err != nil {
		writeError(w, http.StatusBadGateway, "gagal menyiapkan credential OAuth pada workspace channel")
		return
	}
	stateBytes := make([]byte, 32)
	if _, err := rand.Read(stateBytes); err != nil {
		writeError(w, http.StatusInternalServerError, "gagal membuat OAuth state")
		return
	}
	state := hex.EncodeToString(stateBytes)
	stateHash := hashOAuthState(state)
	_, _ = s.db.Exec(r.Context(), "DELETE FROM oauth_states WHERE expires_at <= NOW()")
	expiresAt := time.Now().UTC().Add(10 * time.Minute)
	if _, err := s.db.Exec(r.Context(), "INSERT INTO oauth_states (state_hash, channel_id, expires_at) VALUES ($1,$2,$3)",
		stateHash, channelID, expiresAt); err != nil {
		writeError(w, http.StatusInternalServerError, "gagal menyimpan OAuth state")
		return
	}
	params := url.Values{}
	params.Set("client_id", s.oauthClientID)
	params.Set("redirect_uri", s.oauthRedirectURL)
	params.Set("response_type", "code")
	params.Set("scope", youtubeOAuthScopes)
	params.Set("access_type", "offline")
	params.Set("prompt", "consent")
	params.Set("include_granted_scopes", "true")
	params.Set("state", state)
	authorizationURL := "https://accounts.google.com/o/oauth2/v2/auth?" + params.Encode()
	writeJSON(w, http.StatusOK, map[string]string{"authorization_url": authorizationURL, "expires_in": "600"})
}

func (s *server) googleOAuthCallback(w http.ResponseWriter, r *http.Request) {
	if providerError := strings.TrimSpace(r.URL.Query().Get("error")); providerError != "" {
		http.Error(w, "YouTube authorization was not completed: "+providerError, http.StatusBadRequest)
		return
	}
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	state := strings.TrimSpace(r.URL.Query().Get("state"))
	if code == "" || state == "" {
		http.Error(w, "OAuth callback is missing code or state", http.StatusBadRequest)
		return
	}
	var channelID string
	err := s.db.QueryRow(r.Context(), "DELETE FROM oauth_states WHERE state_hash=$1 AND expires_at > NOW() RETURNING channel_id::text",
		hashOAuthState(state)).Scan(&channelID)
	if err != nil {
		http.Error(w, "OAuth state is invalid, expired, or already used", http.StatusBadRequest)
		return
	}
	var workspaceID, existingYouTubeID string
	if err := s.db.QueryRow(r.Context(), "SELECT COALESCE(engine_workspace_id,''), COALESCE(youtube_channel_id,'') FROM channels WHERE id=$1",
		channelID).Scan(&workspaceID, &existingYouTubeID); err != nil || workspaceID == "" {
		http.Error(w, "Channel workspace is no longer available", http.StatusConflict)
		return
	}
	tokens, err := s.exchangeGoogleCode(r.Context(), code)
	if err != nil {
		http.Error(w, "Google token exchange failed; restart the channel authorization flow", http.StatusBadGateway)
		return
	}
	if tokens.RefreshToken == "" {
		http.Error(w, "Google did not return a refresh token. Revoke this app's access in your Google Account and retry authorization.", http.StatusBadGateway)
		return
	}
	grantedScopes := strings.Fields(tokens.Scope)
	if !containsString(grantedScopes, "https://www.googleapis.com/auth/youtube.upload") ||
		!containsString(grantedScopes, "https://www.googleapis.com/auth/youtube.readonly") ||
		!containsString(grantedScopes, "https://www.googleapis.com/auth/yt-analytics.readonly") {
		http.Error(w, "Google did not grant the required YouTube upload and read-only scopes", http.StatusForbidden)
		return
	}
	youtubeID, _, err := s.fetchGoogleChannel(r.Context(), tokens.AccessToken, existingYouTubeID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	var duplicate bool
	if err := s.db.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM channels WHERE youtube_channel_id=$1 AND id<>$2)",
		youtubeID, channelID).Scan(&duplicate); err != nil || duplicate {
		http.Error(w, "This YouTube channel is already linked to another platform channel", http.StatusConflict)
		return
	}
	tokenMap := map[string]any{
		"access_token": tokens.AccessToken,
		"refresh_token": tokens.RefreshToken,
		"token_type": tokens.TokenType,
		"scope": tokens.Scope,
		"expiry_date": time.Now().Add(time.Duration(tokens.ExpiresIn) * time.Second).UnixMilli(),
	}
	if tokens.IDToken != "" {
		tokenMap["id_token"] = tokens.IDToken
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		http.Error(w, "Unable to finalize channel connection", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback(r.Context())
	if _, err := tx.Exec(r.Context(), "UPDATE channels SET youtube_channel_id=$1, updated_at=NOW() WHERE id=$2", youtubeID, channelID); err != nil {
		http.Error(w, "Unable to associate the authorized YouTube channel", http.StatusConflict)
		return
	}
	if err := s.engine.saveWorkspaceYouTubeTokens(r.Context(), workspaceID, tokenMap); err != nil {
		http.Error(w, "Unable to store YouTube credentials in the isolated channel workspace", http.StatusBadGateway)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		http.Error(w, "Unable to finalize channel connection", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, "<!doctype html><html><head><meta charset=\"utf-8\"><title>YouTube connected</title></head><body style=\"font-family:system-ui;max-width:640px;margin:12vh auto;padding:24px\"><h1>YouTube channel connected</h1><p>Authorization was saved to the isolated channel workspace. You can return to the dashboard.</p><a href=\"/\">Back to YouTube Short Agents</a></body></html>")
}

func (s *server) exchangeGoogleCode(ctx context.Context, code string) (googleTokenPayload, error) {
	form := url.Values{}
	form.Set("code", code)
	form.Set("client_id", s.oauthClientID)
	form.Set("client_secret", s.oauthClientSecret)
	form.Set("redirect_uri", s.oauthRedirectURL)
	form.Set("grant_type", "authorization_code")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.googleTokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return googleTokenPayload{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := s.oauthHTTPClient.Do(req)
	if err != nil {
		return googleTokenPayload{}, err
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return googleTokenPayload{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return googleTokenPayload{}, fmt.Errorf("Google token endpoint returned HTTP %d", resp.StatusCode)
	}
	var tokens googleTokenPayload
	if err := json.Unmarshal(payload, &tokens); err != nil {
		return googleTokenPayload{}, err
	}
	if tokens.AccessToken == "" {
		return googleTokenPayload{}, fmt.Errorf("Google response did not contain access_token")
	}
	return tokens, nil
}

func (s *server) fetchGoogleChannel(ctx context.Context, accessToken, preferredChannelID string) (string, string, error) {
	endpoint, err := url.Parse(s.googleChannelsURL)
	if err != nil {
		return "", "", err
	}
	params := endpoint.Query()
	params.Set("part", "id,snippet")
	params.Set("mine", "true")
	endpoint.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := s.oauthHTTPClient.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("YouTube channels endpoint returned HTTP %d", resp.StatusCode)
	}
	var result googleChannelPayload
	if err := json.Unmarshal(payload, &result); err != nil {
		return "", "", err
	}
	if len(result.Items) == 0 {
		return "", "", fmt.Errorf("Google account has no accessible YouTube channel")
	}
	if preferredChannelID != "" {
		for _, item := range result.Items {
			if item.ID == preferredChannelID { return item.ID, item.Snippet.Title, nil }
		}
		return "", "", fmt.Errorf("authorized Google account does not contain the YouTube Channel ID saved for this channel")
	}
	if len(result.Items) > 1 {
		return "", "", fmt.Errorf("Google account has multiple YouTube channels; save the target YouTube Channel ID on this platform channel before connecting")
	}
	if strings.TrimSpace(result.Items[0].ID) == "" {
		return "", "", fmt.Errorf("Google returned an empty YouTube channel ID")
	}
	return result.Items[0].ID, result.Items[0].Snippet.Title, nil
}

func containsString(values []string, target string) bool {
	for _, value := range values { if value == target { return true } }
	return false
}

func hashOAuthState(state string) string {
	sum := sha256.Sum256([]byte(state))
	return hex.EncodeToString(sum[:])
}
