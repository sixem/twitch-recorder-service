// Entrypoint and runtime loop for the Twitch recorder service.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"time"

	"twitch-recorder/internal/config"
	"twitch-recorder/internal/recording"
	"twitch-recorder/internal/twitch"
	"twitch-recorder/internal/users"
	"twitch-recorder/internal/webhook"
)

const criticalEmitTimeout = 2 * time.Second

func main() {
	startedAt := time.Now().UTC()

	if err := config.LoadEnvFile(getenvDefault("TWITCH_ENV_FILE", ".env")); err != nil {
		log.Printf("error loading env file: %v", err)
	}

	configPath := getenvDefault("TWITCH_RECORDER_CONFIG", "twitch-recorder.conf")
	appConfig, err := config.LoadConfig(configPath)
	if err != nil {
		log.Printf("error loading config: %v", err)
	}
	if err := config.ApplyEnvOverrides(&appConfig); err != nil {
		log.Printf("error applying env overrides: %v", err)
	}
	if err := config.ValidateAppConfig(appConfig); err != nil {
		log.Fatalf("invalid config: %v", err)
	}

	emitter := webhook.NopEmitter()
	var sender *webhook.Sender
	if appConfig.WebhookEnabled {
		var err error
		sender, err = webhook.NewSender(webhook.Config{
			Enabled:        appConfig.WebhookEnabled,
			URL:            appConfig.WebhookURL,
			HMACSecret:     appConfig.WebhookHMACSecret,
			BearerToken:    appConfig.WebhookBearerToken,
			RetryAttempts:  appConfig.WebhookRetryAttempts,
			RetryBaseDelay: appConfig.WebhookRetryBaseDelay,
			EnabledEvents:  appConfig.WebhookEnabledEvents,
			DisabledEvents: appConfig.WebhookDisabledEvents,
			ServiceName:    "twitch-recorder",
			ServiceVersion: Version,
		})
		if err != nil {
			log.Fatalf("error creating webhook sender: %v", err)
		}
		emitter = sender
	}

	clientID := os.Getenv("TWITCH_CLIENT_ID")
	clientSecret := os.Getenv("TWITCH_CLIENT_SECRET")
	if clientID == "" || clientSecret == "" {
		log.Fatal("TWITCH_CLIENT_ID and TWITCH_CLIENT_SECRET must be set")
	}

	store := users.NewUserStore("users.txt")
	state := recording.NewStateManager(recording.Config{
		OutputDir:          appConfig.RecordDir,
		SubdirPerUser:      appConfig.RecordSubdirPerUser,
		Quality:            appConfig.StreamlinkQuality,
		OutputTemplate:     appConfig.StreamlinkOutputTemplate,
		ConfigPath:         appConfig.StreamlinkConfigPath,
		TwitchAPIHeader:    appConfig.StreamlinkTwitchAPIHeader,
		PostProcessEnabled: appConfig.PostProcessEnabled,
		PostProcessFormat:  appConfig.PostProcessFormat,
		FFmpegPath:         appConfig.FFmpegPath,
		WebhookEmitter:     emitter,
	})
	twitchClient := twitch.NewTwitchClient(clientID, clientSecret)

	if _, err := store.LoadIfChanged(); err != nil {
		log.Printf("error loading users: %v", err)
	}

	resolvedUsersDirty := false
	usersByLogin, usersByID, err := refreshUserCache(twitchClient, store.Users())
	if err != nil {
		log.Printf("error resolving users: %v", err)
		resolvedUsersDirty = true
	}

	userTick := time.NewTicker(10 * time.Second)
	pollTick := time.NewTicker(appConfig.PollInterval)
	var heartbeatTick *time.Ticker
	var heartbeatCh <-chan time.Time
	if appConfig.WebhookHeartbeatEnabled {
		heartbeatTick = time.NewTicker(appConfig.WebhookHeartbeatInterval)
		heartbeatCh = heartbeatTick.C
	}
	defer userTick.Stop()
	defer pollTick.Stop()
	if heartbeatTick != nil {
		defer heartbeatTick.Stop()
	}

	// Reused scratch buffers keep per-tick allocations low in the main loop.
	recordingSnapshotScratch := make([]recording.RecordingInfo, 0, len(usersByLogin))
	recordingUsersScratch := make(map[string]struct{}, len(usersByLogin))
	idsToCheckScratch := make([]string, 0, len(usersByLogin))
	heartbeatRecordingScratch := make([]webhook.HeartbeatEntry, 0, len(usersByLogin))
	heartbeatPostprocessScratch := make([]webhook.HeartbeatEntry, 0, len(usersByLogin))

	// Signal handling
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	log.Printf("twitch-recorder (version: %s) started", Version)
	emitEvent(
		emitter,
		webhook.EventServiceStarted,
		webhook.Correlation{},
		webhook.ServiceStartedData{
			PollInterval:       appConfig.PollInterval.String(),
			RecordDir:          appConfig.RecordDir,
			PostprocessEnabled: appConfig.PostProcessEnabled,
			TrackedUserCount:   len(usersByLogin),
		},
	)

	for {
		select {
		case <-userTick.C:
			changed, err := store.LoadIfChanged()
			if err != nil {
				log.Printf("error loading users: %v", err)
				continue
			}
			var currentUsers []string
			if changed || resolvedUsersDirty {
				currentUsers = store.Users()
			}
			if err := reloadResolvedUsersIfNeeded(
				twitchClient,
				currentUsers,
				changed,
				&resolvedUsersDirty,
				&usersByLogin,
				&usersByID,
				state,
				emitter,
			); err != nil {
				log.Printf("error resolving users: %v", err)
				continue
			}

		case <-pollTick.C:
			if resolvedUsersDirty && len(usersByLogin) == 0 {
				log.Printf("initial poll skipped until users resolve")
				continue
			}
			log.Printf("poll tick (%d users)", len(usersByLogin))

			recordingSnapshotScratch = state.ActiveRecordingsInto(recordingSnapshotScratch)
			logRecordingStatus(recordingSnapshotScratch)

			clear(recordingUsersScratch)
			for _, rec := range recordingSnapshotScratch {
				recordingUsersScratch[rec.User] = struct{}{}
			}

			idsToCheckScratch = idsToCheckScratch[:0]
			for user, info := range usersByLogin {
				if _, ok := recordingUsersScratch[user]; ok {
					continue
				}
				idsToCheckScratch = append(idsToCheckScratch, info.ID)
			}
			if len(idsToCheckScratch) == 0 {
				continue
			}

			liveStreams, err := twitchClient.GetLiveStreams(idsToCheckScratch)
			if err != nil {
				log.Printf("error checking live streams: %v", err)
				continue
			}

			for id, stream := range liveStreams {
				user, ok := usersByID[id]
				if !ok {
					continue
				}
				state.EnsureRecording(user, stream)
			}

		case <-heartbeatCh:
			recordingSnapshotScratch = state.ActiveRecordingsInto(recordingSnapshotScratch)
			heartbeatData, nextHeartbeatRecordingScratch, nextHeartbeatPostprocessScratch := buildHeartbeatData(
				recordingSnapshotScratch,
				len(usersByLogin),
				startedAt,
				heartbeatRecordingScratch,
				heartbeatPostprocessScratch,
			)
			heartbeatRecordingScratch = nextHeartbeatRecordingScratch
			heartbeatPostprocessScratch = nextHeartbeatPostprocessScratch
			emitEvent(
				emitter,
				webhook.EventServiceHeartbeat,
				webhook.Correlation{},
				heartbeatData,
			)

		case sig := <-sigCh:
			log.Printf("received signal %s, shutting down", sig)
			recordingSnapshotScratch = state.ActiveRecordingsInto(recordingSnapshotScratch)
			emitCriticalEvent(
				emitter,
				webhook.EventServiceStopping,
				webhook.Correlation{},
				webhook.ServiceStoppingData{
					Reason:               fmt.Sprintf("signal:%s", sig.String()),
					ActiveRecordingCount: len(recordingSnapshotScratch),
				},
			)
			state.StopAll()

			// give children a moment to exit cleanly
			time.Sleep(2 * time.Second)

			recordingSnapshotScratch = state.ActiveRecordingsInto(recordingSnapshotScratch)
			droppedEvents := uint64(0)
			if sender != nil {
				droppedEvents = sender.DroppedCount()
			}
			emitCriticalEvent(
				emitter,
				webhook.EventServiceStopped,
				webhook.Correlation{},
				webhook.ServiceStoppedData{
					RemainingActiveRecordings: len(recordingSnapshotScratch),
					DroppedEventCount:         droppedEvents,
				},
			)

			closeCtx, closeCancel := context.WithTimeout(context.Background(), 10*time.Second)
			if err := emitter.Close(closeCtx); err != nil {
				log.Printf("error while closing webhook sender: %v", err)
			}
			closeCancel()

			log.Println("shutdown complete")
			return
		}
	}
}

type userResolver interface {
	ResolveUsers([]string) (map[string]twitch.TwitchUser, error)
}

type recordingStopper interface {
	StopRecordingWithReason(user, reason string)
}

func reloadResolvedUsersIfNeeded(
	resolver userResolver,
	users []string,
	usersFileChanged bool,
	resolvedUsersDirty *bool,
	usersByLogin *map[string]twitch.TwitchUser,
	usersByID *map[string]twitch.TwitchUser,
	state recordingStopper,
	emitter webhook.Emitter,
) error {
	if !usersFileChanged && !*resolvedUsersDirty {
		return nil
	}

	wasDirty := *resolvedUsersDirty
	nextUsersByLogin, nextUsersByID, err := refreshUserCache(resolver, users)
	if err != nil {
		*resolvedUsersDirty = true
		return err
	}

	for user := range *usersByLogin {
		if _, ok := nextUsersByLogin[user]; !ok {
			state.StopRecordingWithReason(user, "removed_from_users")
		}
	}
	if usersFileChanged {
		addedUsers, removedUsers := diffUserLogins(*usersByLogin, nextUsersByLogin)
		emitEvent(
			emitter,
			webhook.EventUsersReloaded,
			webhook.Correlation{},
			webhook.UsersReloadedData{
				TotalUsers:   len(nextUsersByLogin),
				AddedUsers:   addedUsers,
				RemovedUsers: removedUsers,
			},
		)
	} else if wasDirty {
		log.Printf("resolved users after retry (%d tracked users)", len(nextUsersByLogin))
	}

	*usersByLogin = nextUsersByLogin
	*usersByID = nextUsersByID
	*resolvedUsersDirty = false
	return nil
}

// refreshUserCache maps login names and IDs for the current user list.
func refreshUserCache(client userResolver, users []string) (map[string]twitch.TwitchUser, map[string]twitch.TwitchUser, error) {
	usersByLogin := make(map[string]twitch.TwitchUser)
	usersByID := make(map[string]twitch.TwitchUser)

	if len(users) == 0 {
		return usersByLogin, usersByID, nil
	}

	resolved, err := client.ResolveUsers(users)
	if err != nil {
		return nil, nil, err
	}

	for login, user := range resolved {
		usersByLogin[login] = user
		if user.ID != "" {
			usersByID[user.ID] = user
		}
	}

	for _, login := range users {
		if _, ok := resolved[login]; !ok {
			log.Printf("unknown twitch user %s", login)
		}
	}

	return usersByLogin, usersByID, nil
}

// getenvDefault reads an env var and falls back to a default if empty.
func getenvDefault(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

// logRecordingStatus prints a one-line snapshot for active recordings.
func logRecordingStatus(recordings []recording.RecordingInfo) {
	if len(recordings) == 0 {
		log.Printf("recording status: none")
		return
	}

	parts := make([]string, 0, len(recordings))
	for _, rec := range recordings {
		duration := time.Since(rec.StartedAt).Truncate(time.Second)
		if rec.StartedAt.IsZero() {
			duration = 0
		}
		parts = append(parts, fmt.Sprintf("%s=%d@%s:%s", rec.User, rec.PID, duration, rec.Status))
	}

	log.Printf("recording status: %d active (%s)", len(recordings), strings.Join(parts, ", "))
}

func emitEvent(emitter webhook.Emitter, name webhook.EventName, correlation webhook.Correlation, data any) {
	if emitter == nil {
		return
	}
	if err := emitter.Emit(context.Background(), webhook.Event{
		Name:        name,
		Correlation: correlation,
		Data:        data,
	}); err != nil && !errors.Is(err, webhook.ErrBusy) && !errors.Is(err, webhook.ErrClosed) {
		log.Printf("failed to enqueue webhook event %s: %v", name, err)
	}
}

func emitCriticalEvent(emitter webhook.Emitter, name webhook.EventName, correlation webhook.Correlation, data any) {
	if emitter == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), criticalEmitTimeout)
	defer cancel()

	if err := emitter.EmitCritical(ctx, webhook.Event{
		Name:        name,
		Correlation: correlation,
		Data:        data,
	}); err != nil && !errors.Is(err, webhook.ErrClosed) {
		log.Printf("failed to enqueue critical webhook event %s: %v", name, err)
	}
}

func diffUserLogins(current, next map[string]twitch.TwitchUser) ([]string, []string) {
	added := make([]string, 0)
	removed := make([]string, 0)

	for login := range next {
		if _, ok := current[login]; !ok {
			added = append(added, login)
		}
	}
	for login := range current {
		if _, ok := next[login]; !ok {
			removed = append(removed, login)
		}
	}

	sort.Strings(added)
	sort.Strings(removed)
	return added, removed
}

// buildHeartbeatData materializes heartbeat payload data and reuses caller-owned
// entry buffers to avoid steady allocations on short heartbeat intervals.
func buildHeartbeatData(
	recordings []recording.RecordingInfo,
	trackedUsers int,
	startedAt time.Time,
	activeRecordingsBuf []webhook.HeartbeatEntry,
	activePostprocessBuf []webhook.HeartbeatEntry,
) (webhook.HeartbeatData, []webhook.HeartbeatEntry, []webhook.HeartbeatEntry) {
	activeRecordings := activeRecordingsBuf[:0]
	activePostprocess := activePostprocessBuf[:0]

	for _, rec := range recordings {
		entry := webhook.HeartbeatEntry{
			UserLogin:       rec.User,
			RecordingID:     rec.RecordingID,
			StreamID:        rec.StreamID,
			OutputPath:      rec.OutputPath,
			PID:             rec.PID,
			Status:          string(rec.Status),
			DurationSeconds: durationSecondsSince(rec.StartedAt),
		}
		if !rec.StartedAt.IsZero() {
			entry.StartedAt = rec.StartedAt.UTC().Format(time.RFC3339Nano)
		}
		if rec.Status == recording.StatusPostProcessing {
			activePostprocess = append(activePostprocess, entry)
			continue
		}
		activeRecordings = append(activeRecordings, entry)
	}

	return webhook.HeartbeatData{
		ActiveRecordings:     activeRecordings,
		ActivePostprocessing: activePostprocess,
		Counts: webhook.HeartbeatCounts{
			Recording:    len(activeRecordings),
			Postprocess:  len(activePostprocess),
			TrackedUsers: trackedUsers,
		},
		ServiceUptimeSeconds: durationSecondsSince(startedAt),
		IsIdle:               len(activeRecordings) == 0 && len(activePostprocess) == 0,
	}, activeRecordings, activePostprocess
}

func durationSecondsSince(startedAt time.Time) int64 {
	if startedAt.IsZero() {
		return 0
	}
	return int64(time.Since(startedAt).Truncate(time.Second) / time.Second)
}
