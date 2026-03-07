// Twitch API client and models.
package twitch

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	twitchOAuthURL = "https://id.twitch.tv/oauth2/token"
	twitchHelixURL = "https://api.twitch.tv/helix"
	maxErrorBody   = 2048
)

type TwitchUser struct {
	ID          string
	Login       string
	DisplayName string
}

type TwitchStream struct {
	ID        string
	UserID    string
	UserLogin string
	UserName  string
	GameID    string
	GameName  string
	Title     string
	StartedAt time.Time
}

// TwitchClient handles token management and Helix requests.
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

func (c *TwitchClient) ResolveUsers(logins []string) (map[string]TwitchUser, error) {
	result := make(map[string]TwitchUser)
	if len(logins) == 0 {
		return result, nil
	}

	for _, batch := range chunkStrings(logins, 100) {
		query := url.Values{}
		for _, login := range batch {
			query.Add("login", login)
		}

		var payload struct {
			Data []struct {
				ID          string `json:"id"`
				Login       string `json:"login"`
				DisplayName string `json:"display_name"`
			} `json:"data"`
		}
		if err := c.helixGetJSON(context.Background(), twitchHelixURL+"/users?"+query.Encode(), "users", &payload); err != nil {
			return nil, err
		}

		for _, user := range payload.Data {
			result[user.Login] = TwitchUser{
				ID:          user.ID,
				Login:       user.Login,
				DisplayName: user.DisplayName,
			}
		}
	}

	return result, nil
}

func (c *TwitchClient) GetLiveStreams(userIDs []string) (map[string]TwitchStream, error) {
	live := make(map[string]TwitchStream)
	if len(userIDs) == 0 {
		return live, nil
	}

	for _, batch := range chunkStrings(userIDs, 100) {
		query := url.Values{}
		for _, id := range batch {
			query.Add("user_id", id)
		}

		var payload struct {
			Data []struct {
				ID        string `json:"id"`
				UserID    string `json:"user_id"`
				UserLogin string `json:"user_login"`
				UserName  string `json:"user_name"`
				GameID    string `json:"game_id"`
				GameName  string `json:"game_name"`
				Title     string `json:"title"`
				StartedAt string `json:"started_at"`
			} `json:"data"`
		}
		if err := c.helixGetJSON(context.Background(), twitchHelixURL+"/streams?"+query.Encode(), "streams", &payload); err != nil {
			return nil, err
		}

		for _, stream := range payload.Data {
			startedAt := time.Time{}
			if stream.StartedAt != "" {
				parsed, err := time.Parse(time.RFC3339Nano, stream.StartedAt)
				if err != nil {
					log.Printf("invalid stream started_at for %s: %v", stream.UserID, err)
				} else {
					startedAt = parsed
				}
			}
			live[stream.UserID] = TwitchStream{
				ID:        stream.ID,
				UserID:    stream.UserID,
				UserLogin: stream.UserLogin,
				UserName:  stream.UserName,
				GameID:    stream.GameID,
				GameName:  stream.GameName,
				Title:     stream.Title,
				StartedAt: startedAt,
			}
		}
	}

	return live, nil
}

func (c *TwitchClient) helixGetJSON(ctx context.Context, endpoint string, label string, target any) error {
	for attempt := 0; attempt < 2; attempt++ {
		token, err := c.getToken(ctx)
		if err != nil {
			return err
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Client-ID", c.clientID)
		req.Header.Set("Authorization", "Bearer "+token)

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return err
		}

		if resp.StatusCode == http.StatusUnauthorized && attempt == 0 {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
			c.clearToken()
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			detail, readErr := readErrorDetail(resp.Body)
			_ = resp.Body.Close()
			if readErr != nil {
				return fmt.Errorf("helix request failed (%d): unreadable error response: %w", resp.StatusCode, readErr)
			}
			return fmt.Errorf("helix request failed (%d): %s", resp.StatusCode, detail)
		}
		if err := json.NewDecoder(resp.Body).Decode(target); err != nil {
			_ = resp.Body.Close()
			return fmt.Errorf("decode %s response: %w", label, err)
		}
		_ = resp.Body.Close()
		return nil
	}

	return fmt.Errorf("helix request failed after retry")
}

// getToken returns a cached token when valid, otherwise it fetches a new one.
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

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		detail, readErr := readErrorDetail(resp.Body)
		if readErr != nil {
			return "", time.Time{}, fmt.Errorf("token request failed (%d): unreadable error response: %w", resp.StatusCode, readErr)
		}
		return "", time.Time{}, fmt.Errorf("token request failed (%d): %s", resp.StatusCode, detail)
	}

	var payload struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return "", time.Time{}, fmt.Errorf("decode token response: %w", err)
	}

	if payload.AccessToken == "" || payload.ExpiresIn == 0 {
		return "", time.Time{}, fmt.Errorf("token response missing fields")
	}

	expiry := time.Now().Add(time.Duration(payload.ExpiresIn) * time.Second)
	return payload.AccessToken, expiry, nil
}

func readErrorDetail(r io.Reader) (string, error) {
	body, err := io.ReadAll(io.LimitReader(r, maxErrorBody))
	if err != nil {
		return "", err
	}
	detail := strings.TrimSpace(string(body))
	if detail == "" {
		return "<empty response>", nil
	}
	return detail, nil
}

// chunkStrings splits items into batches of size for API requests.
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
