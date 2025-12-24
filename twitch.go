package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	twitchOAuthURL = "https://id.twitch.tv/oauth2/token"
	twitchHelixURL = "https://api.twitch.tv/helix"
)

type TwitchClient struct {
	clientID     string
	clientSecret string
	httpClient   *http.Client

	tokenMu     sync.Mutex
	accessToken string
	tokenExpiry time.Time
}

func NewTwitchClient(clientID, clientSecret string) *TwitchClient {
	return &TwitchClient{
		clientID:     clientID,
		clientSecret: clientSecret,
		httpClient: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

func (c *TwitchClient) ResolveUsers(logins []string) (map[string]string, error) {
	result := make(map[string]string)
	if len(logins) == 0 {
		return result, nil
	}

	for _, batch := range chunkStrings(logins, 100) {
		query := url.Values{}
		for _, login := range batch {
			query.Add("login", login)
		}

		body, err := c.helixGet(context.Background(), twitchHelixURL+"/users?"+query.Encode())
		if err != nil {
			return nil, err
		}

		var payload struct {
			Data []struct {
				ID    string `json:"id"`
				Login string `json:"login"`
			} `json:"data"`
		}
		if err := json.Unmarshal(body, &payload); err != nil {
			return nil, fmt.Errorf("decode users response: %w", err)
		}

		for _, user := range payload.Data {
			result[user.Login] = user.ID
		}
	}

	return result, nil
}

func (c *TwitchClient) GetLiveUsers(userIDs []string) (map[string]struct{}, error) {
	live := make(map[string]struct{})
	if len(userIDs) == 0 {
		return live, nil
	}

	for _, batch := range chunkStrings(userIDs, 100) {
		query := url.Values{}
		for _, id := range batch {
			query.Add("user_id", id)
		}

		body, err := c.helixGet(context.Background(), twitchHelixURL+"/streams?"+query.Encode())
		if err != nil {
			return nil, err
		}

		var payload struct {
			Data []struct {
				UserID string `json:"user_id"`
			} `json:"data"`
		}
		if err := json.Unmarshal(body, &payload); err != nil {
			return nil, fmt.Errorf("decode streams response: %w", err)
		}

		for _, stream := range payload.Data {
			live[stream.UserID] = struct{}{}
		}
	}

	return live, nil
}

func (c *TwitchClient) helixGet(ctx context.Context, url string) ([]byte, error) {
	for attempt := 0; attempt < 2; attempt++ {
		token, err := c.getToken(ctx)
		if err != nil {
			return nil, err
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Client-ID", c.clientID)
		req.Header.Set("Authorization", "Bearer "+token)

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return nil, err
		}

		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return nil, err
		}

		if resp.StatusCode == http.StatusUnauthorized && attempt == 0 {
			c.clearToken()
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("helix request failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
		}

		return body, nil
	}

	return nil, fmt.Errorf("helix request failed after retry")
}

func (c *TwitchClient) getToken(ctx context.Context) (string, error) {
	c.tokenMu.Lock()
	defer c.tokenMu.Unlock()

	if c.accessToken != "" && time.Until(c.tokenExpiry) > time.Minute {
		return c.accessToken, nil
	}

	token, expiry, err := c.fetchAppToken(ctx)
	if err != nil {
		return "", err
	}

	c.accessToken = token
	c.tokenExpiry = expiry
	return token, nil
}

func (c *TwitchClient) clearToken() {
	c.tokenMu.Lock()
	c.accessToken = ""
	c.tokenExpiry = time.Time{}
	c.tokenMu.Unlock()
}

func (c *TwitchClient) fetchAppToken(ctx context.Context) (string, time.Time, error) {
	form := url.Values{}
	form.Set("client_id", c.clientID)
	form.Set("client_secret", c.clientSecret)
	form.Set("grant_type", "client_credentials")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, twitchOAuthURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", time.Time{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", time.Time{}, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", time.Time{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", time.Time{}, fmt.Errorf("token request failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var payload struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", time.Time{}, fmt.Errorf("decode token response: %w", err)
	}

	if payload.AccessToken == "" || payload.ExpiresIn == 0 {
		return "", time.Time{}, fmt.Errorf("token response missing fields")
	}

	expiry := time.Now().Add(time.Duration(payload.ExpiresIn) * time.Second)
	return payload.AccessToken, expiry, nil
}

func chunkStrings(items []string, size int) [][]string {
	if len(items) == 0 || size <= 0 {
		return nil
	}

	var chunks [][]string
	for i := 0; i < len(items); i += size {
		end := i + size
		if end > len(items) {
			end = len(items)
		}
		chunks = append(chunks, items[i:end])
	}
	return chunks
}
