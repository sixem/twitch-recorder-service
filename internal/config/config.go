// Package config handles loading configuration files and environment overrides.
package config

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// AppConfig stores recorder settings read from config files and environment variables.
type AppConfig struct {
	RecordDir                 string
	RecordSubdirPerUser       bool
	PollInterval              time.Duration
	StreamlinkQuality         string
	StreamlinkOutputTemplate  string
	StreamlinkConfigPath      string
	StreamlinkTwitchAPIHeader string
	PostProcessEnabled        bool
	PostProcessFormat         string
	FFmpegPath                string
}

const (
	// DefaultRecordDir is the base output directory when none is configured.
	DefaultRecordDir = "recordings"
	// DefaultRecordSubdirPerUser creates a per-user subdirectory by default.
	DefaultRecordSubdirPerUser = true
	// DefaultPollInterval is the default Twitch polling interval.
	DefaultPollInterval = 60 * time.Second
	// DefaultStreamlinkQuality is the default streamlink quality.
	DefaultStreamlinkQuality = "best"
	// DefaultStreamlinkOutputTemplate is the default recording filename template.
	DefaultStreamlinkOutputTemplate = "{user}-{time:%Y%m%d%H%M%S}"
	// DefaultPostProcessFormat is the default remux container format.
	DefaultPostProcessFormat = "mp4"
)

// DefaultConfig returns the base config with defaults applied.
func DefaultConfig() AppConfig {
	return AppConfig{
		RecordDir:                DefaultRecordDir,
		RecordSubdirPerUser:      DefaultRecordSubdirPerUser,
		PollInterval:             DefaultPollInterval,
		StreamlinkQuality:        DefaultStreamlinkQuality,
		StreamlinkOutputTemplate: DefaultStreamlinkOutputTemplate,
		StreamlinkConfigPath:     DefaultStreamlinkConfigPath(),
		PostProcessFormat:        DefaultPostProcessFormat,
	}
}

// LoadConfig reads the config file at path and overlays it on defaults.
func LoadConfig(path string) (AppConfig, error) {
	cfg := DefaultConfig()

	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}

		key, value, ok := splitKeyValue(line)
		if !ok {
			return cfg, fmt.Errorf("config %s:%d: expected key=value", path, lineNum)
		}

		switch strings.ToLower(key) {
		case "record_dir":
			cfg.RecordDir = value
		case "record_subdir_per_user":
			parsed, err := parseBoolValue(value)
			if err != nil {
				return cfg, fmt.Errorf("config %s:%d: invalid record_subdir_per_user: %w", path, lineNum, err)
			}
			cfg.RecordSubdirPerUser = parsed
		case "streamlink_quality":
			cfg.StreamlinkQuality = value
		case "poll_interval":
			parsed, err := parseDurationValue(value)
			if err != nil {
				return cfg, fmt.Errorf("config %s:%d: invalid poll_interval: %w", path, lineNum, err)
			}
			cfg.PollInterval = parsed
		case "streamlink_output_template":
			cfg.StreamlinkOutputTemplate = value
		case "streamlink_config_path":
			cfg.StreamlinkConfigPath = value
		case "streamlink_twitch_api_header":
			cfg.StreamlinkTwitchAPIHeader = value
		case "postprocess_enabled":
			parsed, err := parseBoolValue(value)
			if err != nil {
				return cfg, fmt.Errorf("config %s:%d: invalid postprocess_enabled: %w", path, lineNum, err)
			}
			cfg.PostProcessEnabled = parsed
		case "postprocess_format":
			cfg.PostProcessFormat = value
		case "ffmpeg_path":
			cfg.FFmpegPath = value
		default:
			return cfg, fmt.Errorf("config %s:%d: unknown key %q", path, lineNum, key)
		}
	}

	if err := scanner.Err(); err != nil {
		return cfg, err
	}

	return cfg, nil
}

// ApplyEnvOverrides updates cfg with TWITCH_* and STREAMLINK_* environment variables.
func ApplyEnvOverrides(cfg *AppConfig) error {
	if value := strings.TrimSpace(os.Getenv("TWITCH_RECORD_DIR")); value != "" {
		cfg.RecordDir = value
	}
	if value := strings.TrimSpace(os.Getenv("TWITCH_RECORD_SUBDIR_PER_USER")); value != "" {
		parsed, err := parseBoolValue(value)
		if err != nil {
			return fmt.Errorf("env TWITCH_RECORD_SUBDIR_PER_USER: %w", err)
		}
		cfg.RecordSubdirPerUser = parsed
	}
	if value := strings.TrimSpace(os.Getenv("TWITCH_STREAM_QUALITY")); value != "" {
		cfg.StreamlinkQuality = value
	}
	if value := strings.TrimSpace(os.Getenv("TWITCH_POLL_INTERVAL")); value != "" {
		parsed, err := parseDurationValue(value)
		if err != nil {
			return fmt.Errorf("env TWITCH_POLL_INTERVAL: %w", err)
		}
		cfg.PollInterval = parsed
	}
	if value := strings.TrimSpace(os.Getenv("STREAMLINK_OUTPUT_TEMPLATE")); value != "" {
		cfg.StreamlinkOutputTemplate = value
	}
	if value := strings.TrimSpace(os.Getenv("STREAMLINK_CONFIG_PATH")); value != "" {
		cfg.StreamlinkConfigPath = value
	}
	if value := strings.TrimSpace(os.Getenv("STREAMLINK_TWITCH_API_HEADER")); value != "" {
		cfg.StreamlinkTwitchAPIHeader = value
	}
	if value := strings.TrimSpace(os.Getenv("TWITCH_POSTPROCESS_ENABLED")); value != "" {
		parsed, err := parseBoolValue(value)
		if err != nil {
			return fmt.Errorf("env TWITCH_POSTPROCESS_ENABLED: %w", err)
		}
		cfg.PostProcessEnabled = parsed
	}
	if value := strings.TrimSpace(os.Getenv("TWITCH_POSTPROCESS_FORMAT")); value != "" {
		cfg.PostProcessFormat = value
	}
	if value := strings.TrimSpace(os.Getenv("TWITCH_FFMPEG_PATH")); value != "" {
		cfg.FFmpegPath = value
	}
	return nil
}

// LoadEnvFile reads KEY=VALUE pairs from a file without overriding existing env vars.
func LoadEnvFile(path string) error {
	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")

		key, value, ok := splitKeyValue(line)
		if !ok {
			return fmt.Errorf("env %s:%d: expected key=value", path, lineNum)
		}
		if key == "" {
			continue
		}
		if _, exists := os.LookupEnv(key); exists {
			continue
		}
		os.Setenv(key, value)
	}

	return scanner.Err()
}

// splitKeyValue parses a single key=value line and trims optional quotes.
func splitKeyValue(line string) (string, string, bool) {
	parts := strings.SplitN(line, "=", 2)
	if len(parts) != 2 {
		return "", "", false
	}
	key := strings.TrimSpace(parts[0])
	value := strings.TrimSpace(parts[1])
	value = trimOptionalQuotes(value)
	return key, value, true
}

// parseBoolValue enforces boolean values for config/env parsing.
func parseBoolValue(value string) (bool, error) {
	parsed, err := strconv.ParseBool(strings.TrimSpace(value))
	if err != nil {
		return false, fmt.Errorf("expected true/false")
	}
	return parsed, nil
}

// parseDurationValue enforces non-zero duration values.
func parseDurationValue(value string) (time.Duration, error) {
	parsed, err := time.ParseDuration(strings.TrimSpace(value))
	if err != nil {
		return 0, fmt.Errorf("expected duration like 30s or 2m")
	}
	if parsed <= 0 {
		return 0, fmt.Errorf("must be greater than 0")
	}
	return parsed, nil
}

// trimOptionalQuotes removes a single pair of surrounding quotes.
func trimOptionalQuotes(value string) string {
	if len(value) < 2 {
		return value
	}
	if (value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'') {
		return value[1 : len(value)-1]
	}
	return value
}

// DefaultStreamlinkConfigPath resolves the default Streamlink config path.
func DefaultStreamlinkConfigPath() string {
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(xdg, "streamlink", "config")
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".config", "streamlink", "config")
}
