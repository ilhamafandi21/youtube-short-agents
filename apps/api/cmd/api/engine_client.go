package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type engineClient struct {
	baseURL string
	apiKey string
	client  *http.Client
}

func newEngineClient(baseURL, apiKey string) *engineClient {
	return &engineClient{
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		apiKey: strings.TrimSpace(apiKey),
		client: &http.Client{Timeout: 20 * time.Second},
	}
}

func (c *engineClient) enabled() bool {
	return c != nil && c.baseURL != "" && c.apiKey != ""
}

func (c *engineClient) submit(ctx context.Context, input map[string]any, workspaceID string) (string, error) {
	if !c.enabled() { return "", errors.New("YouTube agent URL/API key belum dikonfigurasi") }
	topic := stringValue(input, "topic")
	if topic == "" { return "", errors.New("input production wajib memiliki topic") }
	style := stringValue(input, "style")
	if style == "" { style = "educational" }
	length := stringValue(input, "length")
	if length == "" { length = "short" }

	body, err := json.Marshal(map[string]any{"topic": topic, "style": style, "length": length})
	if err != nil { return "", err }
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/generate", bytes.NewReader(body))
	if err != nil { return "", err }
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", c.apiKey)
	req.Header.Set("x-workspace-id", normalizeWorkspaceID(workspaceID))

	resp, err := c.client.Do(req)
	if err != nil { return "", fmt.Errorf("engine request gagal: %w", err) }
	defer resp.Body.Close()
	payload, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if readErr != nil { return "", readErr }
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("engine menolak job (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(payload)))
	}
	var envelope struct {
		Success bool `json:"success"`
		Result struct {
			ID string `json:"id"`
			JobID string `json:"jobId"`
		} `json:"result"`
	}
	if err := json.Unmarshal(payload, &envelope); err != nil {
		return "", fmt.Errorf("respons engine tidak valid: %w", err)
	}
	id := envelope.Result.JobID
	if id == "" { id = envelope.Result.ID }
	if id == "" { return "", errors.New("engine tidak mengembalikan job ID") }
	return id, nil
}

type engineJobStatus struct {
	Status   string `json:"status"`
	Stage    string `json:"stage"`
	Progress *int   `json:"progress"`
	Title    string `json:"title"`
	Error    string `json:"error"`
	CancelRequested bool `json:"cancelRequested"`
	ProductionID string `json:"production_id"`
}

func (c *engineClient) getStatus(ctx context.Context, jobID, workspaceID string) (engineJobStatus, error) {
	if !c.enabled() {
		return engineJobStatus{}, errors.New("YouTube agent belum dikonfigurasi")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		c.baseURL+"/api/jobs/"+url.PathEscape(jobID), nil)
	if err != nil {
		return engineJobStatus{}, err
	}
	req.Header.Set("x-api-key", c.apiKey)
	req.Header.Set("x-workspace-id", normalizeWorkspaceID(workspaceID))
	resp, err := c.client.Do(req)
	if err != nil {
		return engineJobStatus{}, fmt.Errorf("engine status request gagal: %w", err)
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return engineJobStatus{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return engineJobStatus{}, fmt.Errorf("engine status HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(payload)))
	}
	var status engineJobStatus
	if err := json.Unmarshal(payload, &status); err != nil {
		return engineJobStatus{}, fmt.Errorf("respons status engine tidak valid: %w", err)
	}
	if status.Status == "" {
		return engineJobStatus{}, errors.New("engine tidak mengembalikan status job")
	}
	return status, nil
}

func (c *engineClient) getContent(ctx context.Context, productionID, workspaceID string) (json.RawMessage, error) {
	return c.workspaceJSON(ctx, http.MethodGet, "/api/content/"+url.PathEscape(productionID), workspaceID, nil)
}

func (c *engineClient) approveContent(ctx context.Context, productionID, workspaceID, notes string) (json.RawMessage, error) {
	return c.workspaceJSON(ctx, http.MethodPost, "/api/content/"+url.PathEscape(productionID)+"/approve", workspaceID, map[string]string{"notes": notes})
}

func (c *engineClient) publishContent(ctx context.Context, productionID, workspaceID, privacyStatus string) (json.RawMessage, error) {
	return c.workspaceJSON(ctx, http.MethodPost, "/publish/"+url.PathEscape(productionID), workspaceID, map[string]string{"privacyStatus": privacyStatus})
}

func (c *engineClient) workspaceJSON(ctx context.Context, method, path, workspaceID string, body any) (json.RawMessage, error) {
	if !c.enabled() {
		return nil, errors.New("YouTube agent belum dikonfigurasi")
	}
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil { return nil, err }
		reader = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil { return nil, err }
	req.Header.Set("x-api-key", c.apiKey)
	req.Header.Set("x-workspace-id", normalizeWorkspaceID(workspaceID))
	if body != nil { req.Header.Set("Content-Type", "application/json") }
	resp, err := c.client.Do(req)
	if err != nil { return nil, err }
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil { return nil, err }
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("engine %s %s HTTP %d: %s", method, path, resp.StatusCode, strings.TrimSpace(string(payload)))
	}
	if !json.Valid(payload) {
		return nil, errors.New("engine returned invalid JSON")
	}
	return json.RawMessage(payload), nil
}

func (c *engineClient) downloadVideo(ctx context.Context, productionID, workspaceID string, destination io.Writer) (int64, string, error) {
	if !c.enabled() { return 0, "", errors.New("YouTube agent belum dikonfigurasi") }
	if strings.TrimSpace(productionID) == "" { return 0, "", errors.New("production ID kosong") }
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		c.baseURL+"/api/content/"+url.PathEscape(productionID)+"/asset/video", nil)
	if err != nil { return 0, "", err }
	req.Header.Set("x-api-key", c.apiKey)
	req.Header.Set("x-workspace-id", normalizeWorkspaceID(workspaceID))
	resp, err := c.client.Do(req)
	if err != nil { return 0, "", fmt.Errorf("download asset engine gagal: %w", err) }
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return 0, "", fmt.Errorf("engine asset HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	contentType := resp.Header.Get("Content-Type")
	if contentType != "" && !strings.HasPrefix(strings.ToLower(contentType), "video/") && !strings.Contains(strings.ToLower(contentType), "octet-stream") {
		return 0, "", fmt.Errorf("content type asset tidak didukung: %s", contentType)
	}
	const maxVideoBytes = int64(2 << 30)
	written, err := io.Copy(destination, io.LimitReader(resp.Body, maxVideoBytes+1))
	if err != nil { return written, contentType, err }
	if written > maxVideoBytes { return written, contentType, errors.New("ukuran video melebihi batas 2 GiB") }
	if written == 0 { return 0, contentType, errors.New("engine mengembalikan file video kosong") }
	if contentType == "" { contentType = "video/mp4" }
	return written, contentType, nil
}

func (c *engineClient) resume(ctx context.Context, jobID, stage, workspaceID string) error {
	body := map[string]string{}
	if stage != "" { body["stage"] = stage }
	return c.postJobAction(ctx, jobID, "resume", body, workspaceID)
}

func (c *engineClient) cancel(ctx context.Context, jobID, reason, workspaceID string) error {
	if reason == "" { reason = "Cancelled through platform control API" }
	return c.postJobAction(ctx, jobID, "cancel", map[string]string{"reason": reason}, workspaceID)
}

func (c *engineClient) postJobAction(ctx context.Context, jobID, action string, body any, workspaceID string) error {
	if !c.enabled() { return errors.New("YouTube agent belum dikonfigurasi") }
	payload, err := json.Marshal(body)
	if err != nil { return err }
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.baseURL+"/api/jobs/"+url.PathEscape(jobID)+"/"+action, bytes.NewReader(payload))
	if err != nil { return err }
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", c.apiKey)
	req.Header.Set("x-workspace-id", normalizeWorkspaceID(workspaceID))
	resp, err := c.client.Do(req)
	if err != nil { return fmt.Errorf("engine %s request gagal: %w", action, err) }
	defer resp.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil { return err }
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("engine %s HTTP %d: %s", action, resp.StatusCode, strings.TrimSpace(string(responseBody)))
	}
	var envelope struct { Success *bool `json:"success"`; Error string `json:"error"` }
	if err := json.Unmarshal(responseBody, &envelope); err != nil {
		return fmt.Errorf("respons engine %s tidak valid: %w", action, err)
	}
	if envelope.Success != nil && !*envelope.Success {
		return fmt.Errorf("engine %s ditolak: %s", action, envelope.Error)
	}
	return nil
}

func localWorkspaceCredentials(baseURL, model, ttsURL, ttsVoice, ttsModel string) map[string]any {
	credentials := map[string]any{
		"aiProvider": map[string]any{
			"provider": "ollama",
			"apiKey": "ollama",
			"baseURL": normalizeLocalAIBaseURL(baseURL),
			"model": normalizeLocalAIModel(model),
		},
	}
	if tts := localTTSConfig(ttsURL, ttsVoice, ttsModel); tts != nil {
		credentials["localTts"] = tts
	}
	return credentials
}

func localTTSConfig(baseURL, voice, model string) map[string]any {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" { return nil }
	voice = strings.TrimSpace(voice)
	if voice == "" { voice = "af_heart" }
	model = strings.TrimSpace(model)
	if model == "" { model = "kokoro" }
	return map[string]any{"baseURL": baseURL, "voice": voice, "model": model}
}

func normalizeLocalAIBaseURL(value string) string {
	value = strings.TrimSpace(value)
	if value == "" { return "http://ollama:11434/v1" }
	return value
}

func normalizeLocalAIModel(value string) string {
	value = strings.TrimSpace(value)
	if value == "" { return "qwen3:4b" }
	return value
}

func normalizeWorkspaceID(workspaceID string) string {
	workspaceID = strings.TrimSpace(workspaceID)
	if workspaceID == "" {
		return "default"
	}
	return workspaceID
}

func (c *engineClient) configureWorkspaceYouTube(ctx context.Context, workspaceID, clientID, clientSecret, redirectURI, localAIBaseURL, localAIModel, localTTSURL, localTTSVoice, localTTSModel string) error {
	credentials := map[string]any{
		"aiProvider": map[string]any{
			"provider": "ollama",
			"apiKey": "ollama",
			"baseURL": normalizeLocalAIBaseURL(localAIBaseURL),
			"model": normalizeLocalAIModel(localAIModel),
		},
		"youtube": map[string]any{
			"client_id": clientID,
			"client_secret": clientSecret,
			"redirect_uris": []string{redirectURI},
		},
	}
	if tts := localTTSConfig(localTTSURL, localTTSVoice, localTTSModel); tts != nil {
		credentials["localTts"] = tts
	}
	return c.putWorkspaceConfig(ctx, workspaceID, "credentials", credentials)
}

func (c *engineClient) saveWorkspaceYouTubeTokens(ctx context.Context, workspaceID string, tokens map[string]any) error {
	return c.putWorkspaceConfig(ctx, workspaceID, "tokens", map[string]any{"youtube": tokens})
}

func (c *engineClient) putWorkspaceConfig(ctx context.Context, workspaceID, resource string, body any) error {
	if !c.enabled() {
		return errors.New("YouTube agent belum dikonfigurasi")
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	endpoint := c.baseURL + "/api/workspaces/" + url.PathEscape(normalizeWorkspaceID(workspaceID)) + "/" + resource
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", c.apiKey)
	req.Header.Set("x-workspace-id", normalizeWorkspaceID(workspaceID))
	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("simpan workspace %s gagal: %w", resource, err)
	}
	defer resp.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("workspace %s HTTP %d: %s", resource, resp.StatusCode, strings.TrimSpace(string(responseBody)))
	}
	var envelope struct {
		Success *bool `json:"success"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(responseBody, &envelope); err != nil {
		return fmt.Errorf("respons workspace %s tidak valid: %w", resource, err)
	}
	if envelope.Success != nil && !*envelope.Success {
		return fmt.Errorf("workspace %s ditolak: %s", resource, envelope.Error)
	}
	return nil
}

func (c *engineClient) createWorkspace(ctx context.Context, name, timezone, localAIBaseURL, localAIModel, localTTSURL, localTTSVoice, localTTSModel string) (string, error) {
	if !c.enabled() {
		return "", errors.New("YouTube agent belum dikonfigurasi")
	}
	body, err := json.Marshal(map[string]any{
		"name": name,
		"isolatedCredentials": true,
		"approvalRequired": false,
		"automationPaused": true,
		"timezone": timezone,
		"credentials": localWorkspaceCredentials(localAIBaseURL, localAIModel, localTTSURL, localTTSVoice, localTTSModel),
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/workspaces", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", c.apiKey)
	req.Header.Set("x-workspace-id", "default")
	resp, err := c.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("create engine workspace gagal: %w", err)
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("engine workspace HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(payload)))
	}
	var envelope struct {
		Success bool `json:"success"`
		Result struct {
			ID string `json:"id"`
		} `json:"result"`
	}
	if err := json.Unmarshal(payload, &envelope); err != nil {
		return "", err
	}
	if !envelope.Success || strings.TrimSpace(envelope.Result.ID) == "" {
		return "", errors.New("engine tidak mengembalikan workspace ID")
	}
	return envelope.Result.ID, nil
}

func stringValue(values map[string]any, key string) string {
	value, _ := values[key].(string)
	return strings.TrimSpace(value)
}

func (c *engineClient) updateWorkspaceAutomationPolicy(ctx context.Context, workspaceID string, approvalRequired bool, privacyStatus string, allowAIGeneratedMedia bool, allowAutonomousLearning bool) error {
	result, err := c.workspaceJSON(ctx, http.MethodPut,
		"/api/workspaces/"+url.PathEscape(workspaceID)+"/automation-policy",
		workspaceID, map[string]any{"approvalRequired": approvalRequired, "privacyStatus": privacyStatus, "allowAIGeneratedMedia": allowAIGeneratedMedia, "allowAutonomousLearning": allowAutonomousLearning})
	if err != nil { return err }
	return checkEngineSuccess(result)
}

func (c *engineClient) refreshWorkspaceVideoLearning(ctx context.Context, workspaceID, videoID string) error {
	result, err := c.workspaceJSON(ctx, http.MethodPost,
		"/api/retention/"+url.PathEscape(videoID)+"/refresh",
		workspaceID, map[string]string{"measurementWindow": "7d"})
	if err != nil { return err }
	if err := checkEngineSuccess(result); err != nil { return err }
	var response struct {
		Learning json.RawMessage `json:"learning"`
		Analytics struct {
			Simulated bool `json:"simulated"`
		} `json:"analytics"`
	}
	if err := json.Unmarshal(result, &response); err != nil { return err }
	if response.Analytics.Simulated || len(response.Learning) == 0 || string(response.Learning) == "null" {
		return errors.New("engine did not produce a real analytics learning snapshot")
	}
	return nil
}

func (c *engineClient) getWorkspaceDashboard(ctx context.Context, workspaceID string) (json.RawMessage, error) {
	return c.workspaceJSON(ctx, http.MethodGet, "/api/dashboard", workspaceID, nil)
}

func (c *engineClient) createWorkspaceIdea(ctx context.Context, workspaceID string, input map[string]any) (json.RawMessage, error) {
	return c.workspaceJSON(ctx, http.MethodPost, "/api/ideas", workspaceID, input)
}

func (c *engineClient) updateWorkspaceIdea(ctx context.Context, workspaceID, ideaID string, input map[string]any) (json.RawMessage, error) {
	return c.workspaceJSON(ctx, http.MethodPatch, "/api/ideas/"+url.PathEscape(ideaID), workspaceID, input)
}

func (c *engineClient) generateWorkspaceIdea(ctx context.Context, workspaceID, ideaID, length string) (json.RawMessage, error) {
	if length == "" { length = "short" }
	return c.workspaceJSON(ctx, http.MethodPost, "/api/ideas/"+url.PathEscape(ideaID)+"/generate", workspaceID, map[string]string{"length": length})
}

func (c *engineClient) getWorkspaceVideoAnalytics(ctx context.Context, workspaceID string, discover bool) (json.RawMessage, error) {
	path := "/analytics"
	if discover { path += "?discover=1" }
	return c.workspaceJSON(ctx, http.MethodGet, path, workspaceID, nil)
}

func (c *engineClient) getWorkspaceChannelAnalytics(ctx context.Context, workspaceID string, refresh bool) (json.RawMessage, error) {
	path := "/api/analytics/channel"
	if refresh { path += "?refresh=1" }
	return c.workspaceJSON(ctx, http.MethodGet, path, workspaceID, nil)
}

func (c *engineClient) saveWorkspaceChannelStrategy(ctx context.Context, workspaceID string, strategy map[string]any) (json.RawMessage, error) {
	return c.workspaceJSON(ctx, http.MethodPut, "/api/operator/strategy", workspaceID, strategy)
}
