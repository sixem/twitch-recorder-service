// FFmpeg post-processing and format normalization.
package recording

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"

	"twitch-recorder/internal/config"
	"twitch-recorder/internal/template"
	"twitch-recorder/internal/webhook"
)

type postProcessResult struct {
	Success      bool
	FinalOutput  string
	ErrorMessage string
}

// postProcessRecording remuxes the .ts file into the configured container format.
func (s *StateManager) postProcessRecording(rec *Recorder) postProcessResult {
	if rec == nil || !s.config.PostProcessEnabled {
		return postProcessResult{Success: true}
	}

	inputPath := strings.TrimSpace(rec.OutputPath)
	if inputPath == "" {
		log.Printf("postprocess skipped for %s: empty input path", rec.User)
		errMsg := "empty input path"
		s.emitPostprocessFailed(rec, inputPath, errMsg)
		return postProcessResult{
			Success:      false,
			FinalOutput:  rec.OutputPath,
			ErrorMessage: errMsg,
		}
	}

	format := normalizePostProcessFormat(s.config.PostProcessFormat)
	if format == "" {
		format = config.DefaultPostProcessFormat
	}
	s.emit(
		webhook.EventPostprocessStarted,
		correlationFromRecorder(rec),
		webhook.PostprocessStartedData{
			Stage:       "postprocess",
			IsTerminal:  false,
			UserLogin:   rec.User,
			RecordingID: rec.RecordingID,
			InputPath:   inputPath,
			Format:      format,
		},
	)

	info, err := os.Stat(inputPath)
	if err != nil {
		if os.IsNotExist(err) {
			log.Printf("postprocess skipped for %s: missing input %s", rec.User, inputPath)
			errMsg := fmt.Sprintf("missing input %s", inputPath)
			s.emitPostprocessFailed(rec, inputPath, errMsg)
			return postProcessResult{
				Success:      false,
				FinalOutput:  rec.OutputPath,
				ErrorMessage: errMsg,
			}
		}
		log.Printf("postprocess skipped for %s: stat input failed: %v", rec.User, err)
		errMsg := fmt.Sprintf("stat input failed: %v", err)
		s.emitPostprocessFailed(rec, inputPath, errMsg)
		return postProcessResult{
			Success:      false,
			FinalOutput:  rec.OutputPath,
			ErrorMessage: errMsg,
		}
	}
	if info.Size() == 0 {
		log.Printf("postprocess skipped for %s: input is empty (%s)", rec.User, inputPath)
		errMsg := fmt.Sprintf("input is empty (%s)", inputPath)
		s.emitPostprocessFailed(rec, inputPath, errMsg)
		return postProcessResult{
			Success:      false,
			FinalOutput:  rec.OutputPath,
			ErrorMessage: errMsg,
		}
	}
	if strings.EqualFold(format, "ts") {
		log.Printf("postprocess skipped for %s: output format is ts", rec.User)
		s.emit(
			webhook.EventPostprocessCompleted,
			correlationFromRecorder(rec),
			webhook.PostprocessCompletedData{
				Stage:       "postprocess",
				IsTerminal:  false,
				UserLogin:   rec.User,
				RecordingID: rec.RecordingID,
				InputPath:   inputPath,
				OutputPath:  inputPath,
				Format:      format,
				Skipped:     true,
			},
		)
		return postProcessResult{
			Success:     true,
			FinalOutput: inputPath,
		}
	}

	outputPath := template.EnsureExtension(inputPath, format)
	if outputPath == inputPath {
		log.Printf("postprocess skipped for %s: output matches input", rec.User)
		s.emit(
			webhook.EventPostprocessCompleted,
			correlationFromRecorder(rec),
			webhook.PostprocessCompletedData{
				Stage:       "postprocess",
				IsTerminal:  false,
				UserLogin:   rec.User,
				RecordingID: rec.RecordingID,
				InputPath:   inputPath,
				OutputPath:  inputPath,
				Format:      format,
				Skipped:     true,
			},
		)
		return postProcessResult{
			Success:     true,
			FinalOutput: inputPath,
		}
	}
	if _, err := os.Stat(outputPath); err == nil {
		log.Printf("postprocess skipped for %s: output already exists (%s)", rec.User, outputPath)
		errMsg := fmt.Sprintf("output already exists (%s)", outputPath)
		s.emitPostprocessFailed(rec, inputPath, errMsg)
		return postProcessResult{
			Success:      false,
			FinalOutput:  rec.OutputPath,
			ErrorMessage: errMsg,
		}
	} else if !os.IsNotExist(err) {
		log.Printf("postprocess skipped for %s: output stat failed: %v", rec.User, err)
		errMsg := fmt.Sprintf("output stat failed: %v", err)
		s.emitPostprocessFailed(rec, inputPath, errMsg)
		return postProcessResult{
			Success:      false,
			FinalOutput:  rec.OutputPath,
			ErrorMessage: errMsg,
		}
	}

	ffmpegPath, err := s.resolveFFmpegPath()
	if err != nil {
		log.Printf("postprocess skipped for %s: %v", rec.User, err)
		errMsg := err.Error()
		s.emitPostprocessFailed(rec, inputPath, errMsg)
		return postProcessResult{
			Success:      false,
			FinalOutput:  rec.OutputPath,
			ErrorMessage: errMsg,
		}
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
		errMsg := fmt.Sprintf("%v (ffmpeg output: %s)", err, strings.TrimSpace(string(output)))
		s.emitPostprocessFailed(rec, inputPath, errMsg)
		return postProcessResult{
			Success:      false,
			FinalOutput:  rec.OutputPath,
			ErrorMessage: errMsg,
		}
	}

	if outInfo, err := os.Stat(outputPath); err != nil || outInfo.Size() == 0 {
		if err == nil {
			err = fmt.Errorf("output is empty")
		}
		log.Printf("postprocess failed for %s: output invalid (%s): %v", rec.User, outputPath, err)
		errMsg := fmt.Sprintf("output invalid (%s): %v", outputPath, err)
		s.emitPostprocessFailed(rec, inputPath, errMsg)
		return postProcessResult{
			Success:      false,
			FinalOutput:  rec.OutputPath,
			ErrorMessage: errMsg,
		}
	}

	if err := os.Remove(inputPath); err != nil {
		log.Printf("postprocess completed for %s but failed to remove %s: %v", rec.User, inputPath, err)
		s.emit(
			webhook.EventPostprocessCompleted,
			correlationFromRecorder(rec),
			webhook.PostprocessCompletedData{
				Stage:       "postprocess",
				IsTerminal:  false,
				UserLogin:   rec.User,
				RecordingID: rec.RecordingID,
				InputPath:   inputPath,
				OutputPath:  outputPath,
				Format:      format,
			},
		)
		return postProcessResult{
			Success:     true,
			FinalOutput: outputPath,
		}
	}

	log.Printf("postprocess completed for %s: %s", rec.User, outputPath)
	s.emit(
		webhook.EventPostprocessCompleted,
		correlationFromRecorder(rec),
		webhook.PostprocessCompletedData{
			Stage:       "postprocess",
			IsTerminal:  false,
			UserLogin:   rec.User,
			RecordingID: rec.RecordingID,
			InputPath:   inputPath,
			OutputPath:  outputPath,
			Format:      format,
		},
	)
	return postProcessResult{
		Success:     true,
		FinalOutput: outputPath,
	}
}

func (s *StateManager) emitPostprocessFailed(rec *Recorder, inputPath, message string) {
	format := normalizePostProcessFormat(s.config.PostProcessFormat)
	if format == "" {
		format = config.DefaultPostProcessFormat
	}
	s.emit(
		webhook.EventPostprocessFailed,
		correlationFromRecorder(rec),
		webhook.PostprocessFailedData{
			Stage:       "postprocess",
			IsTerminal:  false,
			UserLogin:   rec.User,
			RecordingID: rec.RecordingID,
			InputPath:   inputPath,
			Format:      format,
			Error: webhook.ErrorData{
				Kind:      "postprocess_failed",
				Message:   message,
				Retriable: false,
			},
		},
	)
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
