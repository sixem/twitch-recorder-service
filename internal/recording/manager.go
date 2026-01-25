// Recording process lifecycle and status tracking.
package recording

import (
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"time"

	"twitch-recorder/internal/config"
	"twitch-recorder/internal/twitch"
)

// NewStateManager builds a manager with sane defaults and normalized paths.
func NewStateManager(cfg Config) *StateManager {
	if cfg.OutputDir == "" {
		cfg.OutputDir = config.DefaultRecordDir
	}
	if cfg.Quality == "" {
		cfg.Quality = config.DefaultStreamlinkQuality
	}
	if cfg.OutputTemplate == "" {
		cfg.OutputTemplate = config.DefaultStreamlinkOutputTemplate
	}
	if cfg.ConfigPath == "" {
		cfg.ConfigPath = config.DefaultStreamlinkConfigPath()
	}
	if cfg.PostProcessFormat == "" {
		cfg.PostProcessFormat = config.DefaultPostProcessFormat
	}

	cfg.OutputDir = expandHome(cfg.OutputDir)
	cfg.OutputTemplate = expandHome(cfg.OutputTemplate)
	cfg.ConfigPath = expandHome(cfg.ConfigPath)
	cfg.FFmpegPath = expandHome(cfg.FFmpegPath)
	cfg.PostProcessFormat = normalizePostProcessFormat(cfg.PostProcessFormat)
	if cfg.PostProcessFormat == "" {
		cfg.PostProcessFormat = config.DefaultPostProcessFormat
	}

	return &StateManager{
		recorders: make(map[string]*Recorder),
		config:    cfg,
	}
}

// EnsureRecording starts a streamlink process if one is not already active.
func (s *StateManager) EnsureRecording(user twitch.TwitchUser, stream twitch.TwitchStream) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if rec, ok := s.recorders[user.Login]; ok && (rec.Status == StatusRecording || rec.Status == StatusPostProcessing) {
		return
	}

	recordedAt := time.Now()
	outputPath, err := s.resolveOutputPath(user, stream, recordedAt, s.config.OutputTemplate)
	if err != nil {
		log.Printf("invalid output template %q: %v", s.config.OutputTemplate, err)
		outputPath, err = s.resolveOutputPath(user, stream, recordedAt, config.DefaultStreamlinkOutputTemplate)
		if err != nil {
			log.Printf("failed to resolve fallback template: %v", err)
			return
		}
	}

	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		log.Printf("failed to create recording dir %s: %v", filepath.Dir(outputPath), err)
		return
	}

	args := []string{
		"--output", outputPath,
	}
	if s.config.ConfigPath != "" {
		args = append(args, "--config", s.config.ConfigPath)
	}
	if s.config.TwitchAPIHeader != "" {
		args = append(args, "--twitch-api-header", s.config.TwitchAPIHeader)
	}
	args = append(args,
		"https://twitch.tv/"+user.Login,
		s.config.Quality,
	)
	cmd := exec.Command("streamlink", args...)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard

	if err := cmd.Start(); err != nil {
		log.Printf("failed to start recorder for %s: %v", user.Login, err)
		return
	}

	rec := &Recorder{
		User:       user.Login,
		Cmd:        cmd,
		PID:        cmd.Process.Pid,
		Status:     StatusRecording,
		OutputPath: outputPath,
		StartedAt:  recordedAt,
	}

	s.recorders[user.Login] = rec

	log.Printf("started recorder for %s (pid=%d, output=%s)", user.Login, rec.PID, rec.OutputPath)

	go s.wait(user.Login, cmd)
}

// ActiveRecordings returns snapshot metadata for status logging.
func (s *StateManager) ActiveRecordings() []RecordingInfo {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]RecordingInfo, 0, len(s.recorders))
	for _, rec := range s.recorders {
		if rec.Status != StatusRecording && rec.Status != StatusPostProcessing {
			continue
		}
		out = append(out, RecordingInfo{
			User:       rec.User,
			PID:        rec.PID,
			OutputPath: rec.OutputPath,
			StartedAt:  rec.StartedAt,
			Status:     rec.Status,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].User < out[j].User
	})
	return out
}

// StopAll signals every active streamlink process to exit.
func (s *StateManager) StopAll() {
	s.mu.Lock()
	defer s.mu.Unlock()

	for user, rec := range s.recorders {
		if rec.Cmd.Process == nil {
			continue
		}

		log.Printf("stopping recorder for %s (pid=%d)", user, rec.PID)
		_ = rec.Cmd.Process.Signal(os.Interrupt)
	}
}

// StopRecording signals a single recording to stop.
func (s *StateManager) StopRecording(user string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	rec, ok := s.recorders[user]
	if !ok || rec.Cmd.Process == nil {
		return
	}

	log.Printf("stopping recorder for %s (pid=%d)", user, rec.PID)
	_ = rec.Cmd.Process.Signal(os.Interrupt)
}

func (s *StateManager) wait(user string, cmd *exec.Cmd) {
	err := cmd.Wait()

	s.mu.Lock()
	rec := s.recorders[user]
	s.mu.Unlock()

	if err != nil {
		log.Printf("recorder for %s exited with error: %v", user, err)
	} else {
		log.Printf("recorder for %s exited normally", user)
	}

	if rec != nil && s.config.PostProcessEnabled {
		s.mu.Lock()
		rec.Status = StatusPostProcessing
		s.mu.Unlock()
	}

	s.postProcessRecording(rec)

	s.mu.Lock()
	delete(s.recorders, user)
	s.mu.Unlock()
}
