// Output path resolution for recordings.
package recording

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"twitch-recorder/internal/config"
	"twitch-recorder/internal/template"
	"twitch-recorder/internal/twitch"
)

const maxOutputPathAttempts = 1000

// resolveOutputPath builds the final output path for a recording.
func (s *StateManager) resolveOutputPath(user twitch.TwitchUser, stream twitch.TwitchStream, recordedAt time.Time, tmpl string) (string, error) {
	expanded, err := template.ExpandFilenameTemplate(tmpl, template.TemplateContext{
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

	outputPath = template.EnsureExtension(outputPath, ".ts")
	return outputPath, nil
}

// ensureAvailableOutputPath chooses a free recording output path by appending
// numeric suffixes when needed. It also avoids postprocess output collisions
// when postprocess is enabled.
func (s *StateManager) ensureAvailableOutputPath(path string) (string, error) {
	format := normalizePostProcessFormat(s.config.PostProcessFormat)
	if format == "" {
		format = config.DefaultPostProcessFormat
	}

	for i := 0; i < maxOutputPathAttempts; i++ {
		candidate := path
		if i > 0 {
			candidate = withNumericSuffix(path, i)
		}

		recordingAvailable, err := pathMissing(candidate)
		if err != nil {
			return "", fmt.Errorf("check recording output path %s: %w", candidate, err)
		}
		if !recordingAvailable {
			continue
		}

		if s.config.PostProcessEnabled && !strings.EqualFold(format, "ts") {
			postprocessPath := template.EnsureExtension(candidate, format)
			postprocessAvailable, err := pathMissing(postprocessPath)
			if err != nil {
				return "", fmt.Errorf("check postprocess output path %s: %w", postprocessPath, err)
			}
			if !postprocessAvailable {
				continue
			}
		}

		return candidate, nil
	}

	return "", fmt.Errorf("no available output path found for %s after %d attempts", path, maxOutputPathAttempts)
}

func pathMissing(path string) (bool, error) {
	_, err := os.Stat(path)
	if err == nil {
		return false, nil
	}
	if os.IsNotExist(err) {
		return true, nil
	}
	return false, err
}

func withNumericSuffix(path string, index int) string {
	ext := filepath.Ext(path)
	if ext == "" {
		return fmt.Sprintf("%s-%d", path, index)
	}
	base := strings.TrimSuffix(path, ext)
	return fmt.Sprintf("%s-%d%s", base, index, ext)
}
