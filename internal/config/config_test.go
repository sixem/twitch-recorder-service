package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// setEnv overrides an environment variable for the duration of the test.
func setEnv(t *testing.T, key, value string) {
	t.Helper()
	prev, existed := os.LookupEnv(key)
	if err := os.Setenv(key, value); err != nil {
		t.Fatalf("setenv %s: %v", key, err)
	}
	t.Cleanup(func() {
		if existed {
			_ = os.Setenv(key, prev)
		} else {
			_ = os.Unsetenv(key)
		}
	})
}

func TestLoadConfigDefaultsWhenMissing(t *testing.T) {
	xdg := filepath.Join(t.TempDir(), "xdg")
	setEnv(t, "XDG_CONFIG_HOME", xdg)

	cfg, err := LoadConfig(filepath.Join(t.TempDir(), "missing.conf"))
	if err != nil {
		t.Fatalf("expected missing config to load defaults: %v", err)
	}

	if cfg.RecordDir != DefaultRecordDir {
		t.Fatalf("expected RecordDir %q, got %q", DefaultRecordDir, cfg.RecordDir)
	}
	if cfg.RecordSubdirPerUser != DefaultRecordSubdirPerUser {
		t.Fatalf("expected RecordSubdirPerUser %v, got %v", DefaultRecordSubdirPerUser, cfg.RecordSubdirPerUser)
	}
	if cfg.PollInterval != DefaultPollInterval {
		t.Fatalf("expected PollInterval %v, got %v", DefaultPollInterval, cfg.PollInterval)
	}
	if cfg.StreamlinkQuality != DefaultStreamlinkQuality {
		t.Fatalf("expected StreamlinkQuality %q, got %q", DefaultStreamlinkQuality, cfg.StreamlinkQuality)
	}
	if cfg.StreamlinkOutputTemplate != DefaultStreamlinkOutputTemplate {
		t.Fatalf("expected StreamlinkOutputTemplate %q, got %q", DefaultStreamlinkOutputTemplate, cfg.StreamlinkOutputTemplate)
	}
	if cfg.PostProcessFormat != DefaultPostProcessFormat {
		t.Fatalf("expected PostProcessFormat %q, got %q", DefaultPostProcessFormat, cfg.PostProcessFormat)
	}

	wantConfigPath := filepath.Join(xdg, "streamlink", "config")
	if cfg.StreamlinkConfigPath != wantConfigPath {
		t.Fatalf("expected StreamlinkConfigPath %q, got %q", wantConfigPath, cfg.StreamlinkConfigPath)
	}
}

func TestLoadConfigParsesOptions(t *testing.T) {
	conf := []byte(`
record_dir=/data/recordings
record_subdir_per_user=false
poll_interval=30s
streamlink_quality=720p
streamlink_output_template={user}-{time:%Y%m%d}
streamlink_config_path=/tmp/streamlink.conf
streamlink_twitch_api_header=Authorization=OAuth token
postprocess_enabled=true
postprocess_format=mov
ffmpeg_path=/usr/bin/ffmpeg
`)
	path := filepath.Join(t.TempDir(), "twitch-recorder.conf")
	if err := os.WriteFile(path, conf, 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("expected config to parse: %v", err)
	}
	if cfg.RecordDir != "/data/recordings" {
		t.Fatalf("unexpected RecordDir: %q", cfg.RecordDir)
	}
	if cfg.RecordSubdirPerUser != false {
		t.Fatalf("expected RecordSubdirPerUser false, got %v", cfg.RecordSubdirPerUser)
	}
	if cfg.PollInterval != 30*time.Second {
		t.Fatalf("expected PollInterval 30s, got %v", cfg.PollInterval)
	}
	if cfg.StreamlinkQuality != "720p" {
		t.Fatalf("unexpected StreamlinkQuality: %q", cfg.StreamlinkQuality)
	}
	if cfg.StreamlinkOutputTemplate != "{user}-{time:%Y%m%d}" {
		t.Fatalf("unexpected StreamlinkOutputTemplate: %q", cfg.StreamlinkOutputTemplate)
	}
	if cfg.StreamlinkConfigPath != "/tmp/streamlink.conf" {
		t.Fatalf("unexpected StreamlinkConfigPath: %q", cfg.StreamlinkConfigPath)
	}
	if cfg.StreamlinkTwitchAPIHeader != "Authorization=OAuth token" {
		t.Fatalf("unexpected StreamlinkTwitchAPIHeader: %q", cfg.StreamlinkTwitchAPIHeader)
	}
	if cfg.PostProcessEnabled != true {
		t.Fatalf("expected PostProcessEnabled true, got %v", cfg.PostProcessEnabled)
	}
	if cfg.PostProcessFormat != "mov" {
		t.Fatalf("unexpected PostProcessFormat: %q", cfg.PostProcessFormat)
	}
	if cfg.FFmpegPath != "/usr/bin/ffmpeg" {
		t.Fatalf("unexpected FFmpegPath: %q", cfg.FFmpegPath)
	}
}

func TestLoadConfigRejectsUnknownKey(t *testing.T) {
	conf := []byte("not_a_real_key=yes\n")
	path := filepath.Join(t.TempDir(), "twitch-recorder.conf")
	if err := os.WriteFile(path, conf, 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	if _, err := LoadConfig(path); err == nil {
		t.Fatalf("expected unknown key to fail")
	}
}

func TestLoadConfigRejectsInvalidBool(t *testing.T) {
	conf := []byte("record_subdir_per_user=maybe\n")
	path := filepath.Join(t.TempDir(), "twitch-recorder.conf")
	if err := os.WriteFile(path, conf, 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	if _, err := LoadConfig(path); err == nil {
		t.Fatalf("expected invalid bool to fail")
	}
}

func TestLoadConfigRejectsInvalidDuration(t *testing.T) {
	conf := []byte("poll_interval=0s\n")
	path := filepath.Join(t.TempDir(), "twitch-recorder.conf")
	if err := os.WriteFile(path, conf, 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	if _, err := LoadConfig(path); err == nil {
		t.Fatalf("expected invalid duration to fail")
	}
}

func TestApplyEnvOverrides(t *testing.T) {
	setEnv(t, "TWITCH_RECORD_DIR", "/tmp/records")
	setEnv(t, "TWITCH_RECORD_SUBDIR_PER_USER", "false")
	setEnv(t, "TWITCH_STREAM_QUALITY", "audio_only")
	setEnv(t, "TWITCH_POLL_INTERVAL", "45s")
	setEnv(t, "STREAMLINK_OUTPUT_TEMPLATE", "{user}-custom")
	setEnv(t, "STREAMLINK_CONFIG_PATH", "/tmp/streamlink.conf")
	setEnv(t, "STREAMLINK_TWITCH_API_HEADER", "Authorization=OAuth abc")
	setEnv(t, "TWITCH_POSTPROCESS_ENABLED", "true")
	setEnv(t, "TWITCH_POSTPROCESS_FORMAT", "mkv")
	setEnv(t, "TWITCH_FFMPEG_PATH", "/usr/bin/ffmpeg")

	cfg := DefaultConfig()
	if err := ApplyEnvOverrides(&cfg); err != nil {
		t.Fatalf("apply env overrides: %v", err)
	}

	if cfg.RecordDir != "/tmp/records" {
		t.Fatalf("unexpected RecordDir: %q", cfg.RecordDir)
	}
	if cfg.RecordSubdirPerUser != false {
		t.Fatalf("expected RecordSubdirPerUser false, got %v", cfg.RecordSubdirPerUser)
	}
	if cfg.StreamlinkQuality != "audio_only" {
		t.Fatalf("unexpected StreamlinkQuality: %q", cfg.StreamlinkQuality)
	}
	if cfg.PollInterval != 45*time.Second {
		t.Fatalf("expected PollInterval 45s, got %v", cfg.PollInterval)
	}
	if cfg.StreamlinkOutputTemplate != "{user}-custom" {
		t.Fatalf("unexpected StreamlinkOutputTemplate: %q", cfg.StreamlinkOutputTemplate)
	}
	if cfg.StreamlinkConfigPath != "/tmp/streamlink.conf" {
		t.Fatalf("unexpected StreamlinkConfigPath: %q", cfg.StreamlinkConfigPath)
	}
	if cfg.StreamlinkTwitchAPIHeader != "Authorization=OAuth abc" {
		t.Fatalf("unexpected StreamlinkTwitchAPIHeader: %q", cfg.StreamlinkTwitchAPIHeader)
	}
	if cfg.PostProcessEnabled != true {
		t.Fatalf("expected PostProcessEnabled true, got %v", cfg.PostProcessEnabled)
	}
	if cfg.PostProcessFormat != "mkv" {
		t.Fatalf("unexpected PostProcessFormat: %q", cfg.PostProcessFormat)
	}
	if cfg.FFmpegPath != "/usr/bin/ffmpeg" {
		t.Fatalf("unexpected FFmpegPath: %q", cfg.FFmpegPath)
	}
}
