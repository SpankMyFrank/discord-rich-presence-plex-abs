package audiobookshelf

import (
	"context"
	"drpp/server/api"
	"drpp/server/config"
	"drpp/server/crypto"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type TestRequest struct {
	ServerUrl string        `json:"serverUrl"`
	ApiToken  crypto.String `json:"apiToken"`
	Username  string        `json:"username"`
}

type TestResponse struct {
	Ok                bool   `json:"ok"`
	Username          string `json:"username"`
	UserId            string `json:"userId"`
	OpenSessionsCount int    `json:"openSessionsCount"`
	ActiveSession     string `json:"activeSession"`
}

type Controller struct {
	configService *config.Service
}

func NewController(configService *config.Service) *Controller {
	return &Controller{configService: configService}
}

func (c *Controller) RegisterRoutes(server *api.Server) {
	api.RegisterRoute(server, c.TestConnection, http.MethodPost, "audiobookshelf/test", http.StatusOK)
}

func (c *Controller) TestConnection(ctx context.Context, input TestRequest) (TestResponse, error) {
	serverUrl := strings.TrimSpace(input.ServerUrl)
	token := strings.TrimSpace(input.ApiToken.Value())
	if token == "" {
		cfg := c.configService.Config()
		token = cfg.Audiobookshelf.ApiToken.Value()
	}
	if serverUrl == "" {
		return TestResponse{}, api.ErrBadRequest("Audiobookshelf Server URL is required", nil)
	}
	if token == "" {
		return TestResponse{}, api.ErrBadRequest("Audiobookshelf API Token is required", nil)
	}

	client := NewClient(serverUrl, token, 10*time.Second)
	me, err := client.GetMe(ctx)
	if err != nil {
		return TestResponse{}, api.ErrBadRequest(fmt.Sprintf("Failed to authenticate with Audiobookshelf: %v", err), nil)
	}

	online, err := client.GetUsersOnline(ctx)
	if err != nil {
		if errors.Is(err, ErrForbidden) {
			return TestResponse{}, api.ErrBadRequest("Connected, but /api/users/online returned 403 Forbidden — an Admin API token is required", nil)
		}
		return TestResponse{}, api.ErrBadRequest(fmt.Sprintf("Failed to query /api/users/online: %v", err), nil)
	}

	targetUsername := strings.TrimSpace(input.Username)
	targetUserId := me.Id
	if targetUsername != "" {
		for _, u := range online.UsersOnline {
			if strings.EqualFold(u.Username, targetUsername) {
				targetUserId = u.Id
				targetUsername = u.Username
				break
			}
		}
	} else {
		targetUsername = me.Username
	}

	var latest *OpenSession
	for i := range online.OpenSessions {
		sess := &online.OpenSessions[i]
		if targetUserId != "" && sess.UserId != targetUserId {
			continue
		}
		if latest == nil || sess.UpdatedAt > latest.UpdatedAt {
			latest = sess
		}
	}

	activeSummary := "No active listening sessions right now"
	if latest != nil {
		ageSec := (time.Now().UnixMilli() - latest.UpdatedAt) / 1000
		title := latest.DisplayTitle
		if title == "" {
			title = latest.MediaMetadata.Title
		}
		clientName := latest.DeviceInfo.ClientName
		if clientName == "" {
			clientName = "Audiobookshelf"
		}
		activeSummary = fmt.Sprintf("%s (%s, updated %ds ago)", title, clientName, max(ageSec, 0))
	}

	return TestResponse{
		Ok:                true,
		Username:          targetUsername,
		UserId:            targetUserId,
		OpenSessionsCount: len(online.OpenSessions),
		ActiveSession:     activeSummary,
	}, nil
}
