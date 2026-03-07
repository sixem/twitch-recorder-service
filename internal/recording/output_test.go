package recording

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"twitch-recorder/internal/twitch"
)

// keepLocalZone makes time.Local deterministic for template formatting tests.
func keepLocalZone(t *testing.T, loc *time.Location) {
	t.Helper()
	prev := time.Local
	time.Local = loc
	t.Cleanup(func() {
		time.Local = prev
	})
}

func TestResolveOutputPathRelativeTemplateUsesBaseDir(t *testing.T) {
	keepLocalZone(t, time.UTC)

	baseDir := filepath.Join(t.TempDir(), "recordings")
	manager := &StateManager{
		config: Config{
			OutputDir:     baseDir,
			SubdirPerUser: true,
			Quality:       "best",
		},
	}

	user := twitch.TwitchUser{Login: "alpha"}
	stream := twitch.TwitchStream{}
	recordedAt := time.Date(2024, time.January, 2, 3, 4, 5, 0, time.UTC)

	got, err := manager.resolveOutputPath(user, stream, recordedAt, "capture")
	if err != nil {
		t.Fatalf("expected output path to resolve: %v", err)
	}

	want := filepath.Join(baseDir, "alpha", "capture.ts")
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}

func TestResolveOutputPathAbsoluteTemplateSkipsBaseDir(t *testing.T) {
	keepLocalZone(t, time.UTC)

	baseDir := filepath.Join(t.TempDir(), "recordings")
	outputDir := t.TempDir()
	templatePath := filepath.Join(outputDir, "capture")

	manager := &StateManager{
		config: Config{
			OutputDir:     baseDir,
			SubdirPerUser: true,
			Quality:       "best",
		},
	}

	got, err := manager.resolveOutputPath(twitch.TwitchUser{}, twitch.TwitchStream{}, time.Now(), templatePath)
	if err != nil {
		t.Fatalf("expected output path to resolve: %v", err)
	}

	want := templatePath + ".ts"
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}

func TestEnsureAvailableOutputPathSkipsExistingPostprocessTarget(t *testing.T) {
	dir := t.TempDir()
	baseTS := filepath.Join(dir, "capture.ts")
	baseMP4 := filepath.Join(dir, "capture.mp4")

	if err := os.WriteFile(baseMP4, []byte("existing"), 0o600); err != nil {
		t.Fatalf("create existing postprocess file: %v", err)
	}

	manager := &StateManager{
		config: Config{
			PostProcessEnabled: true,
			PostProcessFormat:  "mp4",
		},
	}

	got, err := manager.ensureAvailableOutputPath(baseTS)
	if err != nil {
		t.Fatalf("expected available path: %v", err)
	}

	want := filepath.Join(dir, "capture-1.ts")
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}

func TestEnsureAvailableOutputPathSkipsExistingRecordingTarget(t *testing.T) {
	dir := t.TempDir()
	baseTS := filepath.Join(dir, "capture.ts")

	if err := os.WriteFile(baseTS, []byte("existing"), 0o600); err != nil {
		t.Fatalf("create existing recording file: %v", err)
	}

	manager := &StateManager{
		config: Config{
			PostProcessEnabled: true,
			PostProcessFormat:  "mp4",
		},
	}

	got, err := manager.ensureAvailableOutputPath(baseTS)
	if err != nil {
		t.Fatalf("expected available path: %v", err)
	}

	want := filepath.Join(dir, "capture-1.ts")
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}
