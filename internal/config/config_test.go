package config

import (
	"os"
	"path/filepath"
	"reflect"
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
	if cfg.WebhookRetryAttempts != DefaultWebhookRetryAttempts {
		t.Fatalf("expected WebhookRetryAttempts %d, got %d", DefaultWebhookRetryAttempts, cfg.WebhookRetryAttempts)
	}
	if cfg.WebhookRetryBaseDelay != DefaultWebhookRetryBaseDelay {
		t.Fatalf("expected WebhookRetryBaseDelay %v, got %v", DefaultWebhookRetryBaseDelay, cfg.WebhookRetryBaseDelay)
	}
	if cfg.WebhookHeartbeatInterval != DefaultWebhookHeartbeatInterval {
		t.Fatalf("expected WebhookHeartbeatInterval %v, got %v", DefaultWebhookHeartbeatInterval, cfg.WebhookHeartbeatInterval)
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
webhook_enabled=true
webhook_url=https://localhost/hook
webhook_hmac_secret=super-secret
webhook_bearer_token=token123
webhook_retry_attempts=8
webhook_retry_base_delay=1500ms
webhook_enabled_events=recording.started, recording.completed
webhook_disabled_events=service.heartbeat
webhook_heartbeat_enabled=true
webhook_heartbeat_interval=45s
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
	if cfg.WebhookEnabled != true {
		t.Fatalf("expected WebhookEnabled true, got %v", cfg.WebhookEnabled)
	}
	if cfg.WebhookURL != "https://localhost/hook" {
		t.Fatalf("unexpected WebhookURL: %q", cfg.WebhookURL)
	}
	if cfg.WebhookHMACSecret != "super-secret" {
		t.Fatalf("unexpected WebhookHMACSecret: %q", cfg.WebhookHMACSecret)
	}
	if cfg.WebhookBearerToken != "token123" {
		t.Fatalf("unexpected WebhookBearerToken: %q", cfg.WebhookBearerToken)
	}
	if cfg.WebhookRetryAttempts != 8 {
		t.Fatalf("unexpected WebhookRetryAttempts: %d", cfg.WebhookRetryAttempts)
	}
	if cfg.WebhookRetryBaseDelay != 1500*time.Millisecond {
		t.Fatalf("unexpected WebhookRetryBaseDelay: %v", cfg.WebhookRetryBaseDelay)
	}
	if !reflect.DeepEqual(cfg.WebhookEnabledEvents, []string{"recording.started", "recording.completed"}) {
		t.Fatalf("unexpected WebhookEnabledEvents: %#v", cfg.WebhookEnabledEvents)
	}
	if !reflect.DeepEqual(cfg.WebhookDisabledEvents, []string{"service.heartbeat"}) {
		t.Fatalf("unexpected WebhookDisabledEvents: %#v", cfg.WebhookDisabledEvents)
	}
	if cfg.WebhookHeartbeatEnabled != true {
		t.Fatalf("expected WebhookHeartbeatEnabled true, got %v", cfg.WebhookHeartbeatEnabled)
	}
	if cfg.WebhookHeartbeatInterval != 45*time.Second {
		t.Fatalf("unexpected WebhookHeartbeatInterval: %v", cfg.WebhookHeartbeatInterval)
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

func TestLoadConfigRejectsInvalidWebhookAttempts(t *testing.T) {
	conf := []byte("webhook_retry_attempts=0\n")
	path := filepath.Join(t.TempDir(), "twitch-recorder.conf")
	if err := os.WriteFile(path, conf, 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	if _, err := LoadConfig(path); err == nil {
		t.Fatalf("expected invalid webhook_retry_attempts to fail")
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
	setEnv(t, "TWITCH_WEBHOOK_ENABLED", "true")
	setEnv(t, "TWITCH_WEBHOOK_URL", "https://localhost/hook")
	setEnv(t, "TWITCH_WEBHOOK_HMAC_SECRET", "abc")
	setEnv(t, "TWITCH_WEBHOOK_BEARER_TOKEN", "bearer-token")
	setEnv(t, "TWITCH_WEBHOOK_RETRY_ATTEMPTS", "5")
	setEnv(t, "TWITCH_WEBHOOK_RETRY_BASE_DELAY", "3s")
	setEnv(t, "TWITCH_WEBHOOK_ENABLED_EVENTS", "recording.started, recording.completed")
	setEnv(t, "TWITCH_WEBHOOK_DISABLED_EVENTS", "service.heartbeat")
	setEnv(t, "TWITCH_WEBHOOK_HEARTBEAT_ENABLED", "true")
	setEnv(t, "TWITCH_WEBHOOK_HEARTBEAT_INTERVAL", "35s")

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
	if cfg.WebhookEnabled != true {
		t.Fatalf("expected WebhookEnabled true, got %v", cfg.WebhookEnabled)
	}
	if cfg.WebhookURL != "https://localhost/hook" {
		t.Fatalf("unexpected WebhookURL: %q", cfg.WebhookURL)
	}
	if cfg.WebhookHMACSecret != "abc" {
		t.Fatalf("unexpected WebhookHMACSecret: %q", cfg.WebhookHMACSecret)
	}
	if cfg.WebhookBearerToken != "bearer-token" {
		t.Fatalf("unexpected WebhookBearerToken: %q", cfg.WebhookBearerToken)
	}
	if cfg.WebhookRetryAttempts != 5 {
		t.Fatalf("unexpected WebhookRetryAttempts: %d", cfg.WebhookRetryAttempts)
	}
	if cfg.WebhookRetryBaseDelay != 3*time.Second {
		t.Fatalf("unexpected WebhookRetryBaseDelay: %v", cfg.WebhookRetryBaseDelay)
	}
	if !reflect.DeepEqual(cfg.WebhookEnabledEvents, []string{"recording.started", "recording.completed"}) {
		t.Fatalf("unexpected WebhookEnabledEvents: %#v", cfg.WebhookEnabledEvents)
	}
	if !reflect.DeepEqual(cfg.WebhookDisabledEvents, []string{"service.heartbeat"}) {
		t.Fatalf("unexpected WebhookDisabledEvents: %#v", cfg.WebhookDisabledEvents)
	}
	if cfg.WebhookHeartbeatEnabled != true {
		t.Fatalf("expected WebhookHeartbeatEnabled true, got %v", cfg.WebhookHeartbeatEnabled)
	}
	if cfg.WebhookHeartbeatInterval != 35*time.Second {
		t.Fatalf("unexpected WebhookHeartbeatInterval: %v", cfg.WebhookHeartbeatInterval)
	}
}

func TestValidateAppConfigWebhookRules(t *testing.T) {
	cfg := DefaultConfig()
	cfg.WebhookEnabled = true
	cfg.WebhookURL = ""
	if err := ValidateAppConfig(cfg); err == nil {
		t.Fatalf("expected missing webhook_url to fail when enabled")
	}

	cfg.WebhookURL = "ftp://localhost/hook"
	if err := ValidateAppConfig(cfg); err == nil {
		t.Fatalf("expected invalid webhook_url scheme to fail")
	}

	cfg.WebhookURL = "https://localhost/hook"
	cfg.WebhookRetryAttempts = 0
	if err := ValidateAppConfig(cfg); err == nil {
		t.Fatalf("expected retry attempts validation to fail")
	}

	cfg.WebhookRetryAttempts = 3
	cfg.WebhookRetryBaseDelay = 0
	if err := ValidateAppConfig(cfg); err == nil {
		t.Fatalf("expected retry base delay validation to fail")
	}

	cfg.WebhookRetryBaseDelay = 2 * time.Second
	cfg.WebhookHeartbeatEnabled = true
	cfg.WebhookEnabled = false
	if err := ValidateAppConfig(cfg); err == nil {
		t.Fatalf("expected heartbeat to require webhook_enabled=true")
	}

	cfg.WebhookEnabled = true
	cfg.WebhookHeartbeatInterval = 0
	if err := ValidateAppConfig(cfg); err == nil {
		t.Fatalf("expected heartbeat interval validation to fail")
	}

	cfg.WebhookHeartbeatInterval = 30 * time.Second
	if err := ValidateAppConfig(cfg); err != nil {
		t.Fatalf("expected webhook config to validate: %v", err)
	}
}
