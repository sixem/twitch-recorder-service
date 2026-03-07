package webhook

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	internalRequestTimeout = 10 * time.Second
	internalMaxRetryDelay  = 60 * time.Second
	internalQueueSize      = 1
	internalBodyReadLimit  = 2048
)

var (
	// ErrBusy is returned when the sender queue is saturated.
	ErrBusy = errors.New("webhook sender busy")
	// ErrClosed is returned when callers try to emit after sender shutdown.
	ErrClosed = errors.New("webhook sender closed")
)

// Emitter describes the event sink behavior shared by sender and no-op emitters.
type Emitter interface {
	Emit(ctx context.Context, event Event) error
	EmitCritical(ctx context.Context, event Event) error
	Close(ctx context.Context) error
}

// Config controls webhook sender behavior.
type Config struct {
	Enabled        bool
	URL            string
	HMACSecret     string
	BearerToken    string
	RetryAttempts  int
	RetryBaseDelay time.Duration
	EnabledEvents  []string
	DisabledEvents []string
	ServiceName    string
	ServiceVersion string
	Host           string
	HTTPClient     *http.Client
}

type queuedEvent struct {
	name       string
	eventID    string
	occurredAt time.Time
	body       []byte
}

// Sender delivers events to a configured webhook endpoint.
type Sender struct {
	enabled        bool
	url            string
	hmacSecret     string
	bearerToken    string
	retryAttempts  int
	retryBaseDelay time.Duration
	filter         EventFilter
	source         Source
	httpClient     *http.Client

	queue     chan queuedEvent
	abortCh   chan struct{}
	done      chan struct{}
	stateMu   sync.RWMutex
	closed    bool
	closeOnce sync.Once
	abortOnce sync.Once
	dropped   atomic.Uint64
}

// NewSender builds a sender. Disabled senders are valid no-op instances.
func NewSender(cfg Config) (*Sender, error) {
	s := &Sender{
		enabled:    cfg.Enabled,
		abortCh:    make(chan struct{}),
		done:       make(chan struct{}),
		source:     Source{Service: "twitch-recorder", Version: "dev", Host: "unknown"},
		httpClient: cfg.HTTPClient,
	}

	if cfg.ServiceName != "" {
		s.source.Service = cfg.ServiceName
	}
	if cfg.ServiceVersion != "" {
		s.source.Version = cfg.ServiceVersion
	}
	if cfg.Host != "" {
		s.source.Host = cfg.Host
	} else if hostname, err := os.Hostname(); err == nil && strings.TrimSpace(hostname) != "" {
		s.source.Host = hostname
	}

	if !cfg.Enabled {
		close(s.done)
		return s, nil
	}

	if strings.TrimSpace(cfg.URL) == "" {
		return nil, fmt.Errorf("webhook URL is required when enabled")
	}
	s.url = strings.TrimSpace(cfg.URL)
	s.hmacSecret = cfg.HMACSecret
	s.bearerToken = cfg.BearerToken
	s.retryAttempts = cfg.RetryAttempts
	if s.retryAttempts < 1 {
		s.retryAttempts = 6
	}
	s.retryBaseDelay = cfg.RetryBaseDelay
	if s.retryBaseDelay <= 0 {
		s.retryBaseDelay = 2 * time.Second
	}
	if s.httpClient == nil {
		s.httpClient = &http.Client{}
	}
	s.filter = NewEventFilter(cfg.EnabledEvents, cfg.DisabledEvents)
	s.queue = make(chan queuedEvent, internalQueueSize)

	go s.run()

	return s, nil
}

// NopEmitter returns an emitter that ignores all events.
func NopEmitter() Emitter {
	return nopEmitter{}
}

type nopEmitter struct{}

func (nopEmitter) Emit(context.Context, Event) error         { return nil }
func (nopEmitter) EmitCritical(context.Context, Event) error { return nil }
func (nopEmitter) Close(context.Context) error               { return nil }

// Emit queues an event for webhook delivery.
func (s *Sender) Emit(ctx context.Context, event Event) error {
	return s.emit(ctx, event, false)
}

// EmitCritical queues an event and may wait for queue availability until ctx expires.
func (s *Sender) EmitCritical(ctx context.Context, event Event) error {
	return s.emit(ctx, event, true)
}

func (s *Sender) emit(ctx context.Context, event Event, critical bool) error {
	if !s.enabled {
		return nil
	}
	if event.Name == "" {
		return fmt.Errorf("event name is required")
	}
	if !s.filter.Allows(string(event.Name)) {
		return nil
	}

	occurredAt := event.OccurredAt.UTC()
	if occurredAt.IsZero() {
		occurredAt = time.Now().UTC()
	}

	eventID := strings.TrimSpace(event.EventID)
	if eventID == "" {
		eventID = nextEventID()
	}

	envelope := Envelope{
		SchemaVersion: SchemaVersion,
		Event:         string(event.Name),
		EventID:       eventID,
		OccurredAt:    occurredAt.Format(time.RFC3339Nano),
		Source:        s.source,
		Correlation:   event.Correlation,
		Data:          event.Data,
	}

	body, err := json.Marshal(envelope)
	if err != nil {
		return fmt.Errorf("marshal webhook event %s: %w", event.Name, err)
	}

	msg := queuedEvent{
		name:       string(event.Name),
		eventID:    eventID,
		occurredAt: occurredAt,
		body:       body,
	}

	if critical {
		return s.enqueueCritical(ctx, msg)
	}
	return s.enqueue(msg)
}

func (s *Sender) enqueue(msg queuedEvent) error {
	s.stateMu.RLock()
	defer s.stateMu.RUnlock()

	if s.closed {
		return ErrClosed
	}

	select {
	case s.queue <- msg:
		return nil
	default:
		dropped := s.dropped.Add(1)
		log.Printf("webhook sender busy, dropped event %s (event_id=%s, dropped_total=%d)", msg.name, msg.eventID, dropped)
		return ErrBusy
	}
}

func (s *Sender) enqueueCritical(ctx context.Context, msg queuedEvent) error {
	if ctx == nil {
		ctx = context.Background()
	}

	s.stateMu.RLock()
	defer s.stateMu.RUnlock()

	if s.closed {
		return ErrClosed
	}

	select {
	case s.queue <- msg:
		return nil
	case <-ctx.Done():
		dropped := s.dropped.Add(1)
		log.Printf("webhook sender busy, dropped critical event %s (event_id=%s, dropped_total=%d)", msg.name, msg.eventID, dropped)
		return ctx.Err()
	}
}

// DroppedCount reports how many events were dropped due to sender saturation.
func (s *Sender) DroppedCount() uint64 {
	return s.dropped.Load()
}

// Close drains queued events and waits for the worker to exit.
func (s *Sender) Close(ctx context.Context) error {
	if !s.enabled {
		return nil
	}

	s.closeOnce.Do(func() {
		s.stateMu.Lock()
		s.closed = true
		close(s.queue)
		s.stateMu.Unlock()
	})

	select {
	case <-s.done:
		return nil
	case <-ctx.Done():
		s.abortOnce.Do(func() {
			close(s.abortCh)
		})
		return ctx.Err()
	}
}

func (s *Sender) run() {
	defer close(s.done)

	for msg := range s.queue {
		s.sendWithRetry(msg)
	}
}

func (s *Sender) sendWithRetry(msg queuedEvent) {
	delay := s.retryBaseDelay
	for attempt := 1; attempt <= s.retryAttempts; attempt++ {
		err := s.sendOnce(msg)
		if err == nil {
			return
		}
		retryable := isRetryableError(err)

		log.Printf(
			"webhook delivery failed for %s (event_id=%s) attempt %d/%d retryable=%t: %v",
			msg.name,
			msg.eventID,
			attempt,
			s.retryAttempts,
			retryable,
			err,
		)

		if !retryable || attempt == s.retryAttempts {
			return
		}

		if !s.waitRetryDelay(delay) {
			return
		}
		delay = nextRetryDelay(delay)
	}
}

func (s *Sender) sendOnce(msg queuedEvent) error {
	select {
	case <-s.abortCh:
		return deliveryError{message: "sender shutdown requested", retryable: false}
	default:
	}

	ctx, cancel := context.WithTimeout(context.Background(), internalRequestTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url, bytes.NewReader(msg.body))
	if err != nil {
		return err
	}

	timestamp := msg.occurredAt.UTC().Format(time.RFC3339Nano)

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Twitch-Recorder-Event", msg.name)
	req.Header.Set("X-Twitch-Recorder-Event-Id", msg.eventID)
	req.Header.Set("X-Twitch-Recorder-Timestamp", timestamp)

	if strings.TrimSpace(s.hmacSecret) != "" {
		signature := Signature(s.hmacSecret, timestamp, msg.eventID, msg.body)
		req.Header.Set("X-Twitch-Recorder-Signature", "sha256="+signature)
	}
	if token := strings.TrimSpace(s.bearerToken); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		retryable := true
		if errors.Is(err, context.Canceled) {
			retryable = false
		}
		return deliveryError{
			message:   err.Error(),
			retryable: retryable,
		}
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		// Drain without buffering so successful deliveries avoid per-event
		// response allocations while still allowing transport connection reuse.
		var discardBuf [1024]byte
		_, _ = io.CopyBuffer(io.Discard, resp.Body, discardBuf[:])
		return nil
	}

	body, _ := io.ReadAll(io.LimitReader(resp.Body, internalBodyReadLimit))
	detail := strings.TrimSpace(string(body))
	if detail == "" {
		detail = http.StatusText(resp.StatusCode)
	}
	return deliveryError{
		message:   fmt.Sprintf("status %d: %s", resp.StatusCode, detail),
		retryable: isRetryableStatus(resp.StatusCode),
	}
}

func (s *Sender) waitRetryDelay(delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-timer.C:
		return true
	case <-s.abortCh:
		return false
	}
}

type deliveryError struct {
	message   string
	retryable bool
}

func (e deliveryError) Error() string {
	return e.message
}

func isRetryableError(err error) bool {
	var deliveryErr deliveryError
	if errors.As(err, &deliveryErr) {
		return deliveryErr.retryable
	}
	return true
}

func isRetryableStatus(status int) bool {
	return status == http.StatusRequestTimeout || status == http.StatusTooManyRequests || status >= 500
}

func nextRetryDelay(current time.Duration) time.Duration {
	next := current + current/2
	if next <= current {
		next = current + time.Millisecond
	}
	if next > internalMaxRetryDelay {
		return internalMaxRetryDelay
	}
	return next
}

func nextEventID() string {
	now := time.Now().UTC().Format("20060102T150405.000000000")
	random := make([]byte, 6)
	if _, err := rand.Read(random); err != nil {
		return "evt_" + now
	}
	return "evt_" + now + "_" + hex.EncodeToString(random)
}
