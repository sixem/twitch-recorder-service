// Shared recording types and configuration.
package recording

import (
	"os/exec"
	"sync"
	"time"

	"twitch-recorder/internal/webhook"
)

// UserStatus tracks whether a user is currently being recorded.
type UserStatus string

const (
	// StatusOffline means no active recording is running.
	StatusOffline UserStatus = "offline"
	// StatusRecording means a streamlink process is active.
	StatusRecording UserStatus = "recording"
	// StatusPostProcessing means the recording finished and ffmpeg remux is running.
	StatusPostProcessing UserStatus = "postprocess"
)

// Recorder tracks a single streamlink process and its output.
type Recorder struct {
	User        string
	StreamID    string
	RecordingID string
	Cmd         *exec.Cmd
	PID         int
	Status      UserStatus
	OutputPath  string
	StartedAt   time.Time
}

// RecordingInfo is a snapshot of an active recording for status logging.
type RecordingInfo struct {
	User        string
	StreamID    string
	RecordingID string
	PID         int
	OutputPath  string
	StartedAt   time.Time
	Status      UserStatus
}

// Config holds runtime recording behavior.
type Config struct {
	OutputDir          string
	SubdirPerUser      bool
	Quality            string
	OutputTemplate     string
	ConfigPath         string
	TwitchAPIHeader    string
	PostProcessEnabled bool
	PostProcessFormat  string
	FFmpegPath         string
	WebhookEmitter     webhook.Emitter
}

// StateManager coordinates active streamlink processes.
type StateManager struct {
	recorders map[string]*Recorder
	config    Config
	emitter   webhook.Emitter
	mu        sync.Mutex
}
