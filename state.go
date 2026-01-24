package main

import (
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type UserStatus string

const (
	StatusOffline   UserStatus = "offline"
	StatusRecording UserStatus = "recording"
)

type Recorder struct {
	User       string
	Cmd        *exec.Cmd
	PID        int
	Status     UserStatus
	OutputPath string
	StartedAt  time.Time
}

type RecordingInfo struct {
	User       string
	PID        int
	OutputPath string
	StartedAt  time.Time
}

type RecordingConfig struct {
	OutputDir          string
	SubdirPerUser      bool
	Quality            string
	OutputTemplate     string
	ConfigPath         string
	TwitchAPIHeader    string
	PostProcessEnabled bool
	PostProcessFormat  string
	FFmpegPath         string
}

type StateManager struct {
	recorders map[string]*Recorder
	config    RecordingConfig
	mu        sync.Mutex
}

func NewStateManager(config RecordingConfig) *StateManager {
	if config.OutputDir == "" {
		config.OutputDir = defaultRecordDir
	}
	if config.Quality == "" {
		config.Quality = defaultStreamlinkQuality
	}
	if config.OutputTemplate == "" {
		config.OutputTemplate = defaultStreamlinkOutputTemplate
	}
	if config.ConfigPath == "" {
		config.ConfigPath = defaultStreamlinkConfigPath()
	}
	if config.PostProcessFormat == "" {
		config.PostProcessFormat = defaultPostProcessFormat
	}
	config.OutputDir = expandHome(config.OutputDir)
	config.OutputTemplate = expandHome(config.OutputTemplate)
	config.ConfigPath = expandHome(config.ConfigPath)
	config.FFmpegPath = expandHome(config.FFmpegPath)
	config.PostProcessFormat = normalizePostProcessFormat(config.PostProcessFormat)
	if config.PostProcessFormat == "" {
		config.PostProcessFormat = defaultPostProcessFormat
	}

	return &StateManager{
		recorders: make(map[string]*Recorder),
		config:    config,
	}
}

func (s *StateManager) EnsureRecording(user TwitchUser, stream TwitchStream) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if rec, ok := s.recorders[user.Login]; ok && rec.Status == StatusRecording {
		return
	}

	recordedAt := time.Now()
	outputPath, err := s.resolveOutputPath(user, stream, recordedAt, s.config.OutputTemplate)
	if err != nil {
		log.Printf("invalid output template %q: %v", s.config.OutputTemplate, err)
		outputPath, err = s.resolveOutputPath(user, stream, recordedAt, defaultStreamlinkOutputTemplate)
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

func (s *StateManager) resolveOutputPath(user TwitchUser, stream TwitchStream, recordedAt time.Time, template string) (string, error) {
	expanded, err := ExpandFilenameTemplate(template, TemplateContext{
		User:       user,
		Stream:     stream,
		RecordedAt: recordedAt,
		Quality:    s.config.Quality,
	})
	if err != nil {
		return "", err
	}
	expanded = strings.TrimSpace(expanded)
	if expanded == "" {
		return "", fmt.Errorf("template expanded to empty path")
	}

	outputPath := expanded
	if !filepath.IsAbs(outputPath) {
		baseDir := s.config.OutputDir
		if s.config.SubdirPerUser && user.Login != "" {
			baseDir = filepath.Join(baseDir, user.Login)
		}
		if baseDir != "" {
			outputPath = filepath.Join(baseDir, outputPath)
		}
	}

	outputPath = ensureExtension(outputPath, ".ts")
	return outputPath, nil
}

func (s *StateManager) ActiveRecordings() []RecordingInfo {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]RecordingInfo, 0, len(s.recorders))
	for _, rec := range s.recorders {
		if rec.Status != StatusRecording {
			continue
		}
		out = append(out, RecordingInfo{
			User:       rec.User,
			PID:        rec.PID,
			OutputPath: rec.OutputPath,
			StartedAt:  rec.StartedAt,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].User < out[j].User
	})
	return out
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

	s.postProcessRecording(rec)

	s.mu.Lock()
	delete(s.recorders, user)
	s.mu.Unlock()
}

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

// postProcessRecording remuxes the .ts file into the configured container format.
func (s *StateManager) postProcessRecording(rec *Recorder) {
	if rec == nil || !s.config.PostProcessEnabled {
		return
	}

	inputPath := strings.TrimSpace(rec.OutputPath)
	if inputPath == "" {
		log.Printf("postprocess skipped for %s: empty input path", rec.User)
		return
	}

	info, err := os.Stat(inputPath)
	if err != nil {
		if os.IsNotExist(err) {
			log.Printf("postprocess skipped for %s: missing input %s", rec.User, inputPath)
			return
		}
		log.Printf("postprocess skipped for %s: stat input failed: %v", rec.User, err)
		return
	}
	if info.Size() == 0 {
		log.Printf("postprocess skipped for %s: input is empty (%s)", rec.User, inputPath)
		return
	}

	format := normalizePostProcessFormat(s.config.PostProcessFormat)
	if format == "" {
		format = defaultPostProcessFormat
	}
	if strings.EqualFold(format, "ts") {
		log.Printf("postprocess skipped for %s: output format is ts", rec.User)
		return
	}

	outputPath := ensureExtension(inputPath, format)
	if outputPath == inputPath {
		log.Printf("postprocess skipped for %s: output matches input", rec.User)
		return
	}
	if _, err := os.Stat(outputPath); err == nil {
		log.Printf("postprocess skipped for %s: output already exists (%s)", rec.User, outputPath)
		return
	} else if !os.IsNotExist(err) {
		log.Printf("postprocess skipped for %s: output stat failed: %v", rec.User, err)
		return
	}

	ffmpegPath, err := s.resolveFFmpegPath()
	if err != nil {
		log.Printf("postprocess skipped for %s: %v", rec.User, err)
		return
	}

	args := []string{"-nostdin", "-n", "-i", inputPath, "-c", "copy"}
	if format == "mp4" || format == "m4v" || format == "mov" {
		args = append(args, "-movflags", "+faststart")
	}
	args = append(args, outputPath)

	cmd := exec.Command(ffmpegPath, args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		log.Printf("postprocess failed for %s: %v (ffmpeg output: %s)", rec.User, err, strings.TrimSpace(string(output)))
		return
	}

	if outInfo, err := os.Stat(outputPath); err != nil || outInfo.Size() == 0 {
		if err == nil {
			err = fmt.Errorf("output is empty")
		}
		log.Printf("postprocess failed for %s: output invalid (%s): %v", rec.User, outputPath, err)
		return
	}

	if err := os.Remove(inputPath); err != nil {
		log.Printf("postprocess completed for %s but failed to remove %s: %v", rec.User, inputPath, err)
		return
	}

	log.Printf("postprocess completed for %s: %s", rec.User, outputPath)
}

func (s *StateManager) resolveFFmpegPath() (string, error) {
	if path := strings.TrimSpace(s.config.FFmpegPath); path != "" {
		if _, err := os.Stat(path); err != nil {
			return "", fmt.Errorf("ffmpeg_path %s is not accessible: %v", path, err)
		}
		return path, nil
	}
	path, err := exec.LookPath("ffmpeg")
	if err != nil {
		return "", fmt.Errorf("ffmpeg not found in PATH (set TWITCH_FFMPEG_PATH)")
	}
	return path, nil
}

func normalizePostProcessFormat(format string) string {
	format = strings.TrimSpace(format)
	format = strings.TrimPrefix(format, ".")
	return strings.ToLower(format)
}
