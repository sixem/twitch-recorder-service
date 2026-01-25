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
)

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
		format = config.DefaultPostProcessFormat
	}
	if strings.EqualFold(format, "ts") {
		log.Printf("postprocess skipped for %s: output format is ts", rec.User)
		return
	}

	outputPath := template.EnsureExtension(inputPath, format)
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
