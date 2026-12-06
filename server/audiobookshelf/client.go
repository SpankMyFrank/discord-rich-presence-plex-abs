package audiobookshelf

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const maxRespBodyBytes = 8 * 1024 * 1024 // 8 MB

var (
	ErrUnauthorized = errors.New("unauthorized: check Audiobookshelf API token")
	ErrForbidden    = errors.New("forbidden: an Admin API token is required for /api/users/online")
)

type MeResponse struct {
	Id       string `json:"id"`
	Username string `json:"username"`
	Type     string `json:"type"`
}

type UsersOnlineResponse struct {
	UsersOnline  []OnlineUser  `json:"usersOnline"`
	OpenSessions []OpenSession `json:"openSessions"`
}

type OnlineUser struct {
	Id       string `json:"id"`
	Username string `json:"username"`
	Type     string `json:"type"`
}

type OpenSession struct {
	Id            string        `json:"id"`
	UserId        string        `json:"userId"`
	LibraryId     string        `json:"libraryId"`
	LibraryItemId string        `json:"libraryItemId"`
	BookId        string        `json:"bookId"`
	EpisodeId     string        `json:"episodeId"`
	MediaType     string        `json:"mediaType"`
	MediaMetadata MediaMetadata `json:"mediaMetadata"`
	Chapters      []Chapter     `json:"chapters"`
	DisplayTitle  string        `json:"displayTitle"`
	DisplayAuthor string        `json:"displayAuthor"`
	CoverPath     string        `json:"coverPath"`
	Duration      float64       `json:"duration"`
	CurrentTime   float64       `json:"currentTime"`
	TimeListening float64       `json:"timeListening"`
	StartedAt     int64         `json:"startedAt"`
	UpdatedAt     int64         `json:"updatedAt"`
	DeviceInfo    DeviceInfo    `json:"deviceInfo"`
}

type MediaMetadata struct {
	Title  string `json:"title"`
	Author string `json:"author"`
}

type Chapter struct {
	Id    int     `json:"id"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Title string  `json:"title"`
}

type DeviceInfo struct {
	ClientName string `json:"clientName"`
	DeviceName string `json:"deviceName"`
}

type LibraryItemResponse struct {
	Id    string `json:"id"`
	Media struct {
		Chapters []Chapter `json:"chapters"`
	} `json:"media"`
}

type Client struct {
	BaseUrl    string
	Token      string
	httpClient *http.Client
}

func NewClient(baseUrl string, token string, timeout time.Duration) *Client {
	return &Client{
		BaseUrl: strings.TrimRight(strings.TrimSpace(baseUrl), "/"),
		Token:   strings.TrimSpace(token),
		httpClient: &http.Client{
			Timeout: timeout,
		},
	}
}

func (c *Client) GetMe(ctx context.Context) (*MeResponse, error) {
	var resp MeResponse
	if err := c.getJSON(ctx, "/api/me", &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *Client) GetUsersOnline(ctx context.Context) (*UsersOnlineResponse, error) {
	var resp UsersOnlineResponse
	if err := c.getJSON(ctx, "/api/users/online", &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *Client) GetItemChapters(ctx context.Context, libraryItemId string) ([]Chapter, error) {
	if libraryItemId == "" {
		return nil, nil
	}
	var resp LibraryItemResponse
	endpoint := "/api/items/" + url.PathEscape(libraryItemId)
	if err := c.getJSON(ctx, endpoint, &resp); err != nil {
		return nil, err
	}
	return resp.Media.Chapters, nil
}

func (c *Client) GetCoverUrl(libraryItemId string) (string, map[string]string) {
	coverUrl := fmt.Sprintf("%s/api/items/%s/cover", c.BaseUrl, url.PathEscape(libraryItemId))
	headers := map[string]string{
		"Authorization": "Bearer " + c.Token,
	}
	return coverUrl, headers
}

func (c *Client) getJSON(ctx context.Context, endpoint string, target any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseUrl+endpoint, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return ErrUnauthorized
	}
	if resp.StatusCode == http.StatusForbidden {
		return ErrForbidden
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("HTTP %s", resp.Status)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxRespBodyBytes))
	if err != nil {
		return fmt.Errorf("read body: %w", err)
	}
	if err := json.Unmarshal(body, target); err != nil {
		return fmt.Errorf("decode JSON: %w", err)
	}
	return nil
}
