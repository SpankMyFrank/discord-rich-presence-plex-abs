package audiobookshelf

import (
	"context"
	"drpp/server/config"
	"math"
	"strings"
	"sync"
	"time"
)

const requestTimeout = 10 * time.Second

type Activity struct {
	State             string                                         `json:"state"`
	SessionId         string                                         `json:"sessionId"`
	MediaType         string                                         `json:"mediaType"`
	Title             string                                         `json:"title"`
	Author            string                                         `json:"author"`
	ChapterTitle      string                                         `json:"chapterTitle,omitzero"`
	LibraryItemId     string                                         `json:"libraryItemId"`
	CoverPath         string                                         `json:"coverPath,omitzero"`
	ClientName        string                                         `json:"clientName,omitzero"`
	DeviceName        string                                         `json:"deviceName,omitzero"`
	ElapsedDurationMs int64                                          `json:"elapsedDurationMs"`
	DurationMs        int64                                          `json:"durationMs"`
	GetCoverUrl       func(libraryItemId string) (string, map[string]string) `json:"-"`
}

type Service struct {
	cfg    config.Audiobookshelf
	client *Client
	logger *prefixedLogger

	mu     sync.Mutex
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func NewService(cfg config.Audiobookshelf) *Service {
	return &Service{
		cfg:    cfg,
		client: NewClient(cfg.ServerUrl, cfg.ApiToken.Value(), requestTimeout),
		logger: newPrefixedLogger("ABS"),
	}
}

func (s *Service) Start(callback func(activity *Activity)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		return
	}
	var ctx context.Context
	ctx, s.cancel = context.WithCancel(context.Background())
	s.wg.Go(func() {
		s.run(ctx, callback)
	})
}

func (s *Service) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel == nil {
		return
	}
	s.cancel()
	s.cancel = nil
	s.wg.Wait()
	s.logger.Info("Stopped Audiobookshelf monitor")
}

type livenessState struct {
	sessionId             string
	lastUpdatedAt         int64
	lastCurrentTime       float64
	lastObservedAdvanceAt time.Time
	isLive                bool
}

func (s *Service) run(ctx context.Context, callback func(activity *Activity)) {
	pollInterval := time.Duration(max(s.cfg.PollIntervalSeconds, 5)) * time.Second
	staleTimeout := time.Duration(max(s.cfg.StaleTimeoutSeconds, 15)) * time.Second

	var targetUserId string
	var targetUsername string
	if s.cfg.Username != "" {
		targetUsername = strings.TrimSpace(s.cfg.Username)
	}

	chapterCache := make(map[string][]Chapter)
	var tracker livenessState

	emitStopped := func() {
		if !tracker.isLive {
			return
		}
		tracker.isLive = false
		callback(&Activity{
			State:     "stopped",
			SessionId: tracker.sessionId,
		})
	}

	poll := func() {
		if targetUserId == "" && targetUsername == "" {
			me, err := s.client.GetMe(ctx)
			if err != nil {
				if ctx.Err() == nil {
					s.logger.Error(err, "Failed to resolve user identity via /api/me")
				}
				return
			}
			targetUserId = me.Id
			targetUsername = me.Username
			s.logger.Info("Connected as user %q (id=%s)", targetUsername, targetUserId)
		}

		onlineResp, err := s.client.GetUsersOnline(ctx)
		if err != nil {
			if ctx.Err() == nil {
				s.logger.Error(err, "Failed to poll /api/users/online")
			}
			emitStopped()
			return
		}

		if targetUserId == "" && targetUsername != "" {
			for _, u := range onlineResp.UsersOnline {
				if strings.EqualFold(u.Username, targetUsername) {
					targetUserId = u.Id
					s.logger.Info("Resolved username %q to userId %s", targetUsername, targetUserId)
					break
				}
			}
		}

		// Always scan root openSessions[] (not usersOnline[].session, which may hold a stale device session)
		// and select the session with the most recent updatedAt for the target user.
		var latest *OpenSession
		for i := range onlineResp.OpenSessions {
			sess := &onlineResp.OpenSessions[i]
			if targetUserId != "" && sess.UserId != targetUserId {
				continue
			}
			if latest == nil || sess.UpdatedAt > latest.UpdatedAt {
				latest = sess
			}
		}

		if latest == nil {
			emitStopped()
			return
		}

		now := time.Now()
		nowMs := now.UnixMilli()

		// Clock-skew-safe liveness check:
		// 1) If this is a new sessionId, require updatedAt to be within staleTimeout (+ 30s clock-drift grace) of now.
		// 2) On subsequent polls of the same session, track local monotonic time since updatedAt or currentTime last moved.
		if latest.Id != tracker.sessionId {
			ageMs := nowMs - latest.UpdatedAt
			maxInitialAgeMs := staleTimeout.Milliseconds() + 30_000
			if ageMs > maxInitialAgeMs {
				s.logger.Debug("Ignoring stale open session %q (age=%dms > %dms)", latest.Id, ageMs, maxInitialAgeMs)
				emitStopped()
				return
			}
			tracker = livenessState{
				sessionId:             latest.Id,
				lastUpdatedAt:         latest.UpdatedAt,
				lastCurrentTime:       latest.CurrentTime,
				lastObservedAdvanceAt: now,
				isLive:                true,
			}
		} else {
			progressed := latest.UpdatedAt > tracker.lastUpdatedAt || math.Abs(latest.CurrentTime-tracker.lastCurrentTime) > 0.01
			if progressed {
				tracker.lastUpdatedAt = latest.UpdatedAt
				tracker.lastCurrentTime = latest.CurrentTime
				tracker.lastObservedAdvanceAt = now
				tracker.isLive = true
			} else if now.Sub(tracker.lastObservedAdvanceAt) > staleTimeout {
				s.logger.Info("Session %q has not synced for %s, marking stopped", latest.Id, staleTimeout)
				emitStopped()
				return
			}
		}

		if !tracker.isLive {
			return
		}

		chapters := latest.Chapters
		if len(chapters) == 0 && latest.MediaType == "book" && latest.LibraryItemId != "" {
			if cached, ok := chapterCache[latest.LibraryItemId]; ok {
				chapters = cached
			} else if fetched, err := s.client.GetItemChapters(ctx, latest.LibraryItemId); err == nil {
				chapterCache[latest.LibraryItemId] = fetched
				chapters = fetched
			}
		}

		activity := s.buildActivity(latest, chapters)
		callback(activity)
	}

	s.logger.Info("Starting Audiobookshelf monitor (url=%s, interval=%s, staleTimeout=%s)", s.client.BaseUrl, pollInterval, staleTimeout)
	poll()

	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			poll()
		}
	}
}

func (s *Service) buildActivity(sess *OpenSession, chapters []Chapter) *Activity {
	title := strings.TrimSpace(sess.DisplayTitle)
	if title == "" {
		title = strings.TrimSpace(sess.MediaMetadata.Title)
	}
	author := strings.TrimSpace(sess.DisplayAuthor)
	if author == "" {
		author = strings.TrimSpace(sess.MediaMetadata.Author)
	}
	if author == "" {
		author = strings.TrimSpace(sess.MediaMetadata.Title)
	}

	var activeChapter *Chapter
	for i := range chapters {
		ch := &chapters[i]
		if sess.CurrentTime >= ch.Start && sess.CurrentTime < ch.End {
			activeChapter = ch
			break
		}
	}

	elapsedSec := max(sess.CurrentTime, 0)
	durationSec := max(sess.Duration, 0)
	chapterTitle := ""

	if activeChapter != nil {
		chapterTitle = strings.TrimSpace(activeChapter.Title)
		if sess.MediaType == "book" && s.cfg.AudiobookTimerMode == "chapter" && activeChapter.End > activeChapter.Start {
			elapsedSec = max(sess.CurrentTime-activeChapter.Start, 0)
			durationSec = activeChapter.End - activeChapter.Start
		}
	}

	return &Activity{
		State:             "playing",
		SessionId:         sess.Id,
		MediaType:         sess.MediaType,
		Title:             title,
		Author:            author,
		ChapterTitle:      chapterTitle,
		LibraryItemId:     sess.LibraryItemId,
		CoverPath:         sess.CoverPath,
		ClientName:        sess.DeviceInfo.ClientName,
		DeviceName:        sess.DeviceInfo.DeviceName,
		ElapsedDurationMs: int64(elapsedSec * 1000),
		DurationMs:        int64(durationSec * 1000),
		GetCoverUrl:       s.client.GetCoverUrl,
	}
}
