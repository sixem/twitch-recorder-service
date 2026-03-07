// Recording process lifecycle and status tracking.
package recording

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"twitch-recorder/internal/config"
	"twitch-recorder/internal/twitch"
	"twitch-recorder/internal/webhook"
)

const criticalEmitTimeout = 2 * time.Second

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
	emitter := cfg.WebhookEmitter
	if emitter == nil {
		emitter = webhook.NopEmitter()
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
		emitter:   emitter,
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
	recordingID := buildRecordingID(user.Login, stream.ID, recordedAt)
	resolvedOutputPath, err := s.resolveOutputPath(user, stream, recordedAt, s.config.OutputTemplate)
	if err != nil {
		log.Printf("invalid output template %q: %v", s.config.OutputTemplate, err)
		resolvedOutputPath, err = s.resolveOutputPath(user, stream, recordedAt, config.DefaultStreamlinkOutputTemplate)
		if err != nil {
			log.Printf("failed to resolve fallback template: %v", err)
			s.emit(
				webhook.EventRecordingStartFailed,
				webhook.Correlation{RecordingID: recordingID, StreamID: stream.ID, UserLogin: user.Login},
				webhook.RecordingStartFailedData{
					Stage:      "recording",
					IsTerminal: false,
					User:       webhookUser(user),
					Stream:     webhookStream(stream),
					Error: webhook.ErrorData{
						Kind:      "output_path_resolve_failed",
						Message:   err.Error(),
						Retriable: false,
					},
				},
			)
			return
		}
	}
	outputPath, err := s.ensureAvailableOutputPath(resolvedOutputPath)
	if err != nil {
		log.Printf("failed to pick available output path for %s: %v", user.Login, err)
		s.emit(
			webhook.EventRecordingStartFailed,
			webhook.Correlation{RecordingID: recordingID, StreamID: stream.ID, UserLogin: user.Login},
			webhook.RecordingStartFailedData{
				Stage:               "recording",
				IsTerminal:          false,
				User:                webhookUser(user),
				Stream:              webhookStream(stream),
				AttemptedOutputPath: resolvedOutputPath,
				Error: webhook.ErrorData{
					Kind:      "output_path_unavailable",
					Message:   err.Error(),
					Retriable: false,
				},
			},
		)
		return
	}
	if outputPath != resolvedOutputPath {
		log.Printf("output path for %s already exists, using %s instead of %s", user.Login, outputPath, resolvedOutputPath)
	}

	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		log.Printf("failed to create recording dir %s: %v", filepath.Dir(outputPath), err)
		s.emit(
			webhook.EventRecordingStartFailed,
			webhook.Correlation{RecordingID: recordingID, StreamID: stream.ID, UserLogin: user.Login},
			webhook.RecordingStartFailedData{
				Stage:               "recording",
				IsTerminal:          false,
				User:                webhookUser(user),
				Stream:              webhookStream(stream),
				AttemptedOutputPath: outputPath,
				Error: webhook.ErrorData{
					Kind:      "mkdir_failed",
					Message:   err.Error(),
					Retriable: false,
				},
			},
		)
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
		s.emit(
			webhook.EventRecordingStartFailed,
			webhook.Correlation{RecordingID: recordingID, StreamID: stream.ID, UserLogin: user.Login},
			webhook.RecordingStartFailedData{
				Stage:               "recording",
				IsTerminal:          false,
				User:                webhookUser(user),
				Stream:              webhookStream(stream),
				AttemptedOutputPath: outputPath,
				Error: webhook.ErrorData{
					Kind:      "process_start_failed",
					Message:   err.Error(),
					Retriable: true,
				},
			},
		)
		return
	}

	rec := &Recorder{
		User:        user.Login,
		StreamID:    stream.ID,
		RecordingID: recordingID,
		Cmd:         cmd,
		PID:         cmd.Process.Pid,
		Status:      StatusRecording,
		OutputPath:  outputPath,
		StartedAt:   recordedAt,
	}

	s.recorders[user.Login] = rec

	log.Printf("started recorder for %s (pid=%d, output=%s)", user.Login, rec.PID, rec.OutputPath)
	s.emit(
		webhook.EventRecordingStarted,
		correlationFromRecorder(rec),
		webhook.RecordingStartedData{
			Stage:      "recording",
			IsTerminal: false,
			User:       webhookUser(user),
			Stream:     webhookStream(stream),
			Recording: webhook.RecordingData{
				ID:         rec.RecordingID,
				StreamID:   rec.StreamID,
				OutputPath: rec.OutputPath,
				Quality:    s.config.Quality,
				PID:        rec.PID,
				StartedAt:  rec.StartedAt.UTC().Format(time.RFC3339Nano),
			},
		},
	)

	go s.wait(user.Login, cmd)
}

// ActiveRecordingsInto appends active recording snapshot metadata into dst,
// sorts by user, and returns the resulting slice.
//
// Callers can reuse dst across poll ticks to reduce recurring allocations.
func (s *StateManager) ActiveRecordingsInto(dst []RecordingInfo) []RecordingInfo {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := dst[:0]
	for _, rec := range s.recorders {
		if rec.Status != StatusRecording && rec.Status != StatusPostProcessing {
			continue
		}
		out = append(out, RecordingInfo{
			User:        rec.User,
			StreamID:    rec.StreamID,
			RecordingID: rec.RecordingID,
			PID:         rec.PID,
			OutputPath:  rec.OutputPath,
			StartedAt:   rec.StartedAt,
			Status:      rec.Status,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].User < out[j].User
	})
	return out
}

// ActiveRecordings returns snapshot metadata for status logging.
func (s *StateManager) ActiveRecordings() []RecordingInfo {
	return s.ActiveRecordingsInto(nil)
}

// StopAll signals every active streamlink process to exit.
func (s *StateManager) StopAll() {
	s.mu.Lock()
	defer s.mu.Unlock()

	for user, rec := range s.recorders {
		s.stopRecordingLocked(user, rec, "shutdown")
	}
}

// StopRecording signals a single recording to stop.
func (s *StateManager) StopRecording(user string) {
	s.StopRecordingWithReason(user, "manual")
}

// StopRecordingWithReason signals a single recording to stop.
func (s *StateManager) StopRecordingWithReason(user, reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	rec, ok := s.recorders[user]
	if !ok {
		return
	}

	s.stopRecordingLocked(user, rec, reason)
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

	if rec != nil {
		exitData := exitDataFromWait(cmd, err)
		durationSeconds := durationSecondsSince(rec.StartedAt)
		exited := webhook.RecordingExitedData{
			Stage:           "recording",
			IsTerminal:      false,
			UserLogin:       rec.User,
			RecordingID:     rec.RecordingID,
			OutputPath:      rec.OutputPath,
			DurationSeconds: durationSeconds,
			Exit:            exitData,
		}
		if err != nil {
			exited.Error = &webhook.ErrorData{
				Kind:      "process_exit_failed",
				Message:   err.Error(),
				Retriable: false,
			}
		}
		s.emit(webhook.EventRecordingExited, correlationFromRecorder(rec), exited)
	}

	postResult := postProcessResult{
		Success:     true,
		FinalOutput: "",
	}
	if rec != nil {
		postResult.FinalOutput = rec.OutputPath
	}
	if rec != nil && s.config.PostProcessEnabled {
		postResult = s.postProcessRecording(rec)
	}

	if rec != nil {
		durationSeconds := durationSecondsSince(rec.StartedAt)
		if err == nil && postResult.Success {
			s.emitCritical(
				webhook.EventRecordingCompleted,
				correlationFromRecorder(rec),
				webhook.RecordingCompletedData{
					Stage:              "recording",
					IsTerminal:         true,
					UserLogin:          rec.User,
					RecordingID:        rec.RecordingID,
					FinalOutputPath:    postResult.FinalOutput,
					DurationSeconds:    durationSeconds,
					PostprocessEnabled: s.config.PostProcessEnabled,
				},
			)
		} else {
			errorData := webhook.ErrorData{
				Kind:      "process_exit_failed",
				Message:   "streamlink exited with error",
				Retriable: false,
			}
			if err != nil {
				errorData.Message = err.Error()
			} else if !postResult.Success {
				errorData.Kind = "postprocess_failed"
				errorData.Message = postResult.ErrorMessage
			}
			s.emitCritical(
				webhook.EventRecordingFailed,
				correlationFromRecorder(rec),
				webhook.RecordingFailedData{
					Stage:              "recording",
					IsTerminal:         true,
					UserLogin:          rec.User,
					RecordingID:        rec.RecordingID,
					FinalOutputPath:    postResult.FinalOutput,
					DurationSeconds:    durationSeconds,
					PostprocessEnabled: s.config.PostProcessEnabled,
					Error:              errorData,
				},
			)
		}
	}

	s.mu.Lock()
	delete(s.recorders, user)
	s.mu.Unlock()
}

func (s *StateManager) stopRecordingLocked(user string, rec *Recorder, reason string) {
	if rec == nil || rec.Cmd.Process == nil {
		return
	}

	log.Printf("stopping recorder for %s (pid=%d)", user, rec.PID)
	_ = rec.Cmd.Process.Signal(os.Interrupt)
	s.emit(
		webhook.EventRecordingStopRequested,
		correlationFromRecorder(rec),
		webhook.RecordingStopRequestedData{
			Stage:       "recording",
			IsTerminal:  false,
			Reason:      reason,
			UserLogin:   rec.User,
			RecordingID: rec.RecordingID,
		},
	)
}

func (s *StateManager) emit(name webhook.EventName, correlation webhook.Correlation, data any) {
	if s.emitter == nil {
		return
	}
	if err := s.emitter.Emit(context.Background(), webhook.Event{
		Name:        name,
		Correlation: correlation,
		Data:        data,
	}); err != nil && !errors.Is(err, webhook.ErrBusy) && !errors.Is(err, webhook.ErrClosed) {
		log.Printf("failed to enqueue webhook event %s: %v", name, err)
	}
}

func (s *StateManager) emitCritical(name webhook.EventName, correlation webhook.Correlation, data any) {
	if s.emitter == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), criticalEmitTimeout)
	defer cancel()

	if err := s.emitter.EmitCritical(ctx, webhook.Event{
		Name:        name,
		Correlation: correlation,
		Data:        data,
	}); err != nil && !errors.Is(err, webhook.ErrClosed) {
		log.Printf("failed to enqueue critical webhook event %s: %v", name, err)
	}
}

func buildRecordingID(userLogin, streamID string, recordedAt time.Time) string {
	userLogin = strings.TrimSpace(userLogin)
	if userLogin == "" {
		userLogin = "unknown"
	}
	streamID = strings.TrimSpace(streamID)
	if streamID == "" {
		streamID = "unknown"
	}
	return fmt.Sprintf("%s_%s_%s", userLogin, streamID, recordedAt.UTC().Format("20060102T150405Z"))
}

func correlationFromRecorder(rec *Recorder) webhook.Correlation {
	if rec == nil {
		return webhook.Correlation{}
	}
	return webhook.Correlation{
		RecordingID: rec.RecordingID,
		StreamID:    rec.StreamID,
		UserLogin:   rec.User,
	}
}

func webhookUser(user twitch.TwitchUser) webhook.UserData {
	return webhook.UserData{
		ID:          user.ID,
		Login:       user.Login,
		DisplayName: user.DisplayName,
	}
}

func webhookStream(stream twitch.TwitchStream) webhook.StreamData {
	startedAt := ""
	if !stream.StartedAt.IsZero() {
		startedAt = stream.StartedAt.UTC().Format(time.RFC3339Nano)
	}
	return webhook.StreamData{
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

func exitDataFromWait(cmd *exec.Cmd, waitErr error) webhook.ExitData {
	exitData := webhook.ExitData{
		Status:   "success",
		ExitCode: 0,
	}
	if waitErr != nil {
		exitData.Status = "error"
	}

	if cmd == nil || cmd.ProcessState == nil {
		if waitErr != nil {
			exitData.ExitCode = -1
		}
		return exitData
	}

	exitData.ExitCode = cmd.ProcessState.ExitCode()
	if status, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		exitData.Signal = status.Signal().String()
	}
	return exitData
}

func durationSecondsSince(startedAt time.Time) int64 {
	if startedAt.IsZero() {
		return 0
	}
	return int64(time.Since(startedAt).Truncate(time.Second) / time.Second)
}
