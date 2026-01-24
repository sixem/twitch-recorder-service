package template

import (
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

func TestExpandFilenameTemplateBasic(t *testing.T) {
	keepLocalZone(t, time.UTC)

	ctx := TemplateContext{
		User: twitch.TwitchUser{
			Login: "testuser",
		},
		Stream: twitch.TwitchStream{
			ID:    "123456789",
			Title: "Hello World",
		},
		RecordedAt: time.Date(2024, time.January, 2, 3, 4, 5, 0, time.UTC),
		Quality:    "best",
	}

	got, err := ExpandFilenameTemplate("{user}-{stream_id}-{time:%Y%m%d}", ctx)
	if err != nil {
		t.Fatalf("expected template to expand, got error: %v", err)
	}
	if got != "testuser-123456789-20240102" {
		t.Fatalf("unexpected expansion: %q", got)
	}
}

func TestExpandFilenameTemplateEscapes(t *testing.T) {
	ctx := TemplateContext{}

	got, err := ExpandFilenameTemplate("pre{{mid}}post", ctx)
	if err != nil {
		t.Fatalf("expected escapes to expand, got error: %v", err)
	}
	if got != "pre{mid}post" {
		t.Fatalf("unexpected escape expansion: %q", got)
	}
}

func TestExpandFilenameTemplateUnknownToken(t *testing.T) {
	ctx := TemplateContext{}

	if _, err := ExpandFilenameTemplate("{unknown}", ctx); err == nil {
		t.Fatalf("expected unknown token to fail")
	}
}

func TestExpandFilenameTemplateGoTimeLayout(t *testing.T) {
	keepLocalZone(t, time.UTC)

	ctx := TemplateContext{
		RecordedAt: time.Date(2024, time.February, 3, 11, 22, 33, 0, time.UTC),
	}

	got, err := ExpandFilenameTemplate("{time:2006-01-02}", ctx)
	if err != nil {
		t.Fatalf("expected Go layout to expand, got error: %v", err)
	}
	if got != "2024-02-03" {
		t.Fatalf("unexpected Go layout expansion: %q", got)
	}
}

func TestSanitizeFilenameValue(t *testing.T) {
	got := sanitizeFilenameValue("  hello   world  ")
	if got != "hello-world" {
		t.Fatalf("unexpected sanitized value: %q", got)
	}
}

func TestSanitizeFilenameValueReservedName(t *testing.T) {
	got := sanitizeFilenameValue("CON")
	if got != "_CON" {
		t.Fatalf("expected reserved name to be prefixed, got %q", got)
	}
}

func TestEnsureExtensionReservedName(t *testing.T) {
	got := EnsureExtension("con", "ts")
	if got != "_con.ts" {
		t.Fatalf("expected reserved name to be prefixed, got %q", got)
	}
}
