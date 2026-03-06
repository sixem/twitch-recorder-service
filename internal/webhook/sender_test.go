package webhook

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestNextRetryDelay(t *testing.T) {
	delay := 2 * time.Second
	delay = nextRetryDelay(delay)
	if delay != 3*time.Second {
		t.Fatalf("expected 3s, got %v", delay)
	}
	delay = nextRetryDelay(delay)
	if delay != 4500*time.Millisecond {
		t.Fatalf("expected 4.5s, got %v", delay)
	}
	delay = nextRetryDelay(delay)
	if delay != 6750*time.Millisecond {
		t.Fatalf("expected 6.75s, got %v", delay)
	}

	delay = 59 * time.Second
	delay = nextRetryDelay(delay)
	if delay != internalMaxRetryDelay {
		t.Fatalf("expected max delay %v, got %v", internalMaxRetryDelay, delay)
	}
}

func TestSenderDeliversSignedWebhook(t *testing.T) {
	var gotHeader http.Header
	var gotBody []byte

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		r.Body.Close()
		gotHeader = r.Header.Clone()
		gotBody = append([]byte(nil), body...)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	sender, err := NewSender(Config{
		Enabled:        true,
		URL:            srv.URL,
		HMACSecret:     "topsecret",
		BearerToken:    "token123",
		RetryAttempts:  1,
		RetryBaseDelay: 2 * time.Second,
		ServiceName:    "twitch-recorder",
		ServiceVersion: "test",
		Host:           "test-host",
	})
	if err != nil {
		t.Fatalf("new sender: %v", err)
	}

	occurredAt := time.Date(2026, time.March, 6, 12, 0, 0, 123000000, time.UTC)
	err = sender.Emit(context.Background(), Event{
		Name:       EventServiceStarted,
		EventID:    "evt_fixed",
		OccurredAt: occurredAt,
		Data:       ServiceStartedData{PollInterval: "60s"},
	})
	if err != nil {
		t.Fatalf("emit: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := sender.Close(ctx); err != nil {
		t.Fatalf("close: %v", err)
	}

	if gotHeader.Get("X-Twitch-Recorder-Event") != string(EventServiceStarted) {
		t.Fatalf("unexpected event header: %q", gotHeader.Get("X-Twitch-Recorder-Event"))
	}
	if gotHeader.Get("X-Twitch-Recorder-Event-Id") != "evt_fixed" {
		t.Fatalf("unexpected event id header: %q", gotHeader.Get("X-Twitch-Recorder-Event-Id"))
	}
	timestamp := occurredAt.Format(time.RFC3339Nano)
	if gotHeader.Get("X-Twitch-Recorder-Timestamp") != timestamp {
		t.Fatalf("unexpected timestamp header: %q", gotHeader.Get("X-Twitch-Recorder-Timestamp"))
	}
	if gotHeader.Get("Authorization") != "Bearer token123" {
		t.Fatalf("unexpected authorization header: %q", gotHeader.Get("Authorization"))
	}

	expectedSig := Signature("topsecret", timestamp, "evt_fixed", gotBody)
	if gotHeader.Get("X-Twitch-Recorder-Signature") != "sha256="+expectedSig {
		t.Fatalf("unexpected signature header: %q", gotHeader.Get("X-Twitch-Recorder-Signature"))
	}

	var envelope Envelope
	if err := json.Unmarshal(gotBody, &envelope); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	if envelope.Event != string(EventServiceStarted) {
		t.Fatalf("unexpected envelope event: %q", envelope.Event)
	}
	if envelope.Source.Host != "test-host" {
		t.Fatalf("unexpected source host: %q", envelope.Source.Host)
	}
}

func TestSenderRetriesUntilSuccess(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		current := attempts.Add(1)
		if current < 4 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	sender, err := NewSender(Config{
		Enabled:        true,
		URL:            srv.URL,
		RetryAttempts:  4,
		RetryBaseDelay: 10 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("new sender: %v", err)
	}

	if err := sender.Emit(context.Background(), Event{Name: EventServiceStarted}); err != nil {
		t.Fatalf("emit: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := sender.Close(ctx); err != nil {
		t.Fatalf("close: %v", err)
	}

	if got := attempts.Load(); got != 4 {
		t.Fatalf("expected 4 attempts, got %d", got)
	}
}

func TestSenderDoesNotRetryOnBadRequest(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer srv.Close()

	sender, err := NewSender(Config{
		Enabled:        true,
		URL:            srv.URL,
		RetryAttempts:  6,
		RetryBaseDelay: 10 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("new sender: %v", err)
	}

	if err := sender.Emit(context.Background(), Event{Name: EventServiceStarted}); err != nil {
		t.Fatalf("emit: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := sender.Close(ctx); err != nil {
		t.Fatalf("close: %v", err)
	}

	if got := attempts.Load(); got != 1 {
		t.Fatalf("expected no retries for HTTP 400, got %d attempts", got)
	}
}

func TestSenderEmitAfterCloseReturnsErrClosed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	sender, err := NewSender(Config{
		Enabled:        true,
		URL:            srv.URL,
		RetryAttempts:  1,
		RetryBaseDelay: 10 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("new sender: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := sender.Close(ctx); err != nil {
		t.Fatalf("close: %v", err)
	}

	err = sender.Emit(context.Background(), Event{Name: EventServiceStarted})
	if !errors.Is(err, ErrClosed) {
		t.Fatalf("expected ErrClosed after sender close, got %v", err)
	}
}

func TestSenderDropOnBusy(t *testing.T) {
	release := make(chan struct{})
	started := make(chan struct{}, 1)
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		select {
		case started <- struct{}{}:
		default:
		}
		<-release
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	sender, err := NewSender(Config{
		Enabled:        true,
		URL:            srv.URL,
		RetryAttempts:  1,
		RetryBaseDelay: 10 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("new sender: %v", err)
	}

	if err := sender.Emit(context.Background(), Event{Name: EventServiceStarted}); err != nil {
		t.Fatalf("emit #1: %v", err)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatalf("first request did not reach server in time")
	}
	if err := sender.Emit(context.Background(), Event{Name: EventServiceStarted}); err != nil {
		t.Fatalf("emit #2: %v", err)
	}
	err = sender.Emit(context.Background(), Event{Name: EventServiceStarted})
	if !errors.Is(err, ErrBusy) {
		t.Fatalf("expected ErrBusy on third emit, got %v", err)
	}

	close(release)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := sender.Close(ctx); err != nil {
		t.Fatalf("close: %v", err)
	}

	if sender.DroppedCount() == 0 {
		t.Fatalf("expected dropped events to be tracked")
	}
	if got := attempts.Load(); got != 2 {
		t.Fatalf("expected two delivered requests, got %d", got)
	}
}
