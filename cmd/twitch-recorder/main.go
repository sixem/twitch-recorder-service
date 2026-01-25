// Entrypoint and runtime loop for the Twitch recorder service.
package main

import (
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"twitch-recorder/internal/config"
	"twitch-recorder/internal/recording"
	"twitch-recorder/internal/twitch"
	"twitch-recorder/internal/users"
)

func main() {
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
	})
	twitchClient := twitch.NewTwitchClient(clientID, clientSecret)

	if _, err := store.LoadIfChanged(); err != nil {
		log.Printf("error loading users: %v", err)
	}

	usersByLogin, usersByID, err := refreshUserCache(twitchClient, store.Users())
	if err != nil {
		log.Printf("error resolving users: %v", err)
	}

	userTick := time.NewTicker(10 * time.Second)
	pollTick := time.NewTicker(appConfig.PollInterval)
	defer userTick.Stop()
	defer pollTick.Stop()

	// Signal handling
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	log.Printf("twitch-recorder (version: %s) started", Version)

	for {
		select {
		case <-userTick.C:
			changed, err := store.LoadIfChanged()
			if err != nil {
				log.Printf("error loading users: %v", err)
				continue
			}
			if changed {
				nextUsersByLogin, nextUsersByID, err := refreshUserCache(twitchClient, store.Users())
				if err != nil {
					log.Printf("error resolving users: %v", err)
					continue
				}
				for user := range usersByLogin {
					if _, ok := nextUsersByLogin[user]; !ok {
						state.StopRecording(user)
					}
				}
				usersByLogin = nextUsersByLogin
				usersByID = nextUsersByID
			}

		case <-pollTick.C:
			log.Printf("poll tick (%d users)", len(usersByLogin))

			recordings := state.ActiveRecordings()
			logRecordingStatus(recordings)

			recordingUsers := make(map[string]struct{}, len(recordings))
			for _, rec := range recordings {
				recordingUsers[rec.User] = struct{}{}
			}

			idsToCheck := make([]string, 0, len(usersByLogin))
			for user, info := range usersByLogin {
				if _, ok := recordingUsers[user]; ok {
					continue
				}
				idsToCheck = append(idsToCheck, info.ID)
			}
			if len(idsToCheck) == 0 {
				continue
			}

			liveStreams, err := twitchClient.GetLiveStreams(idsToCheck)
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

		case sig := <-sigCh:
			log.Printf("received signal %s, shutting down", sig)
			state.StopAll()

			// give children a moment to exit cleanly
			time.Sleep(2 * time.Second)

			log.Println("shutdown complete")
			return
		}
	}
}

// refreshUserCache maps login names and IDs for the current user list.
func refreshUserCache(client *twitch.TwitchClient, users []string) (map[string]twitch.TwitchUser, map[string]twitch.TwitchUser, error) {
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
