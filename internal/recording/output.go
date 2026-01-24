// Output path resolution for recordings.
package recording

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"twitch-recorder/internal/template"
	"twitch-recorder/internal/twitch"
)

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
