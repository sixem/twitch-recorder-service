package main

import (
	"context"
	"errors"
	"testing"

	"twitch-recorder/internal/twitch"
	"twitch-recorder/internal/webhook"
)

func TestReloadResolvedUsersRetriesDirtyCacheWithoutFileChange(t *testing.T) {
	resolver := &fakeUserResolver{
		resolved: map[string]twitch.TwitchUser{
			"alice": {ID: "1", Login: "alice", DisplayName: "Alice"},
		},
	}
	stopper := &fakeRecordingStopper{}
	emitter := &capturingEmitter{}
	usersByLogin := map[string]twitch.TwitchUser{}
	usersByID := map[string]twitch.TwitchUser{}
	dirty := true

	err := reloadResolvedUsersIfNeeded(
		resolver,
		[]string{"alice"},
		false,
		&dirty,
		&usersByLogin,
		&usersByID,
		stopper,
		emitter,
	)
	if err != nil {
		t.Fatalf("expected dirty retry to resolve users: %v", err)
	}
	if resolver.calls != 1 {
		t.Fatalf("expected resolver to be called once, got %d", resolver.calls)
	}
	if dirty {
		t.Fatal("expected dirty flag to be cleared after successful retry")
	}
	if got := usersByLogin["alice"]; got.ID != "1" {
		t.Fatalf("expected resolved user to be installed by login, got %#v", got)
	}
	if got := usersByID["1"]; got.Login != "alice" {
		t.Fatalf("expected resolved user to be installed by id, got %#v", got)
	}
	if len(emitter.events) != 0 {
		t.Fatalf("expected dirty retry without users.txt change not to emit reload event, got %d events", len(emitter.events))
	}
	if len(stopper.stopped) != 0 {
		t.Fatalf("expected no recordings to stop, got %#v", stopper.stopped)
	}
}

func TestReloadResolvedUsersDoesNothingWhenCleanAndUnchanged(t *testing.T) {
	resolver := &fakeUserResolver{
		resolved: map[string]twitch.TwitchUser{
			"alice": {ID: "1", Login: "alice", DisplayName: "Alice"},
		},
	}
	usersByLogin := map[string]twitch.TwitchUser{
		"bob": {ID: "2", Login: "bob", DisplayName: "Bob"},
	}
	usersByID := map[string]twitch.TwitchUser{
		"2": {ID: "2", Login: "bob", DisplayName: "Bob"},
	}
	dirty := false

	err := reloadResolvedUsersIfNeeded(
		resolver,
		nil,
		false,
		&dirty,
		&usersByLogin,
		&usersByID,
		&fakeRecordingStopper{},
		&capturingEmitter{},
	)
	if err != nil {
		t.Fatalf("expected clean unchanged reload to be a no-op: %v", err)
	}
	if resolver.calls != 0 {
		t.Fatalf("expected resolver not to be called, got %d calls", resolver.calls)
	}
	if dirty {
		t.Fatal("expected dirty flag to remain clear")
	}
	if got := usersByLogin["bob"]; got.ID != "2" {
		t.Fatalf("expected login cache to remain unchanged, got %#v", got)
	}
	if got := usersByID["2"]; got.Login != "bob" {
		t.Fatalf("expected id cache to remain unchanged, got %#v", got)
	}
}

func TestReloadResolvedUsersKeepsDirtyStateOnRetryFailure(t *testing.T) {
	resolveErr := errors.New("temporary twitch failure")
	resolver := &fakeUserResolver{err: resolveErr}
	usersByLogin := map[string]twitch.TwitchUser{
		"bob": {ID: "2", Login: "bob", DisplayName: "Bob"},
	}
	usersByID := map[string]twitch.TwitchUser{
		"2": {ID: "2", Login: "bob", DisplayName: "Bob"},
	}
	dirty := true

	err := reloadResolvedUsersIfNeeded(
		resolver,
		[]string{"alice"},
		false,
		&dirty,
		&usersByLogin,
		&usersByID,
		&fakeRecordingStopper{},
		&capturingEmitter{},
	)
	if !errors.Is(err, resolveErr) {
		t.Fatalf("expected retry error %v, got %v", resolveErr, err)
	}
	if !dirty {
		t.Fatal("expected dirty flag to remain set after failed retry")
	}
	if got := usersByLogin["bob"]; got.ID != "2" {
		t.Fatalf("expected existing login cache to remain installed, got %#v", got)
	}
	if got := usersByID["2"]; got.Login != "bob" {
		t.Fatalf("expected existing id cache to remain installed, got %#v", got)
	}
}

func TestReloadResolvedUsersStopsRemovedUsersAfterDirtyRecovery(t *testing.T) {
	resolver := &fakeUserResolver{
		resolved: map[string]twitch.TwitchUser{
			"alice": {ID: "1", Login: "alice", DisplayName: "Alice"},
		},
	}
	stopper := &fakeRecordingStopper{}
	usersByLogin := map[string]twitch.TwitchUser{
		"bob": {ID: "2", Login: "bob", DisplayName: "Bob"},
	}
	usersByID := map[string]twitch.TwitchUser{
		"2": {ID: "2", Login: "bob", DisplayName: "Bob"},
	}
	dirty := true

	err := reloadResolvedUsersIfNeeded(
		resolver,
		[]string{"alice"},
		false,
		&dirty,
		&usersByLogin,
		&usersByID,
		stopper,
		&capturingEmitter{},
	)
	if err != nil {
		t.Fatalf("expected dirty retry to resolve users: %v", err)
	}
	if len(stopper.stopped) != 1 || stopper.stopped[0] != "bob:removed_from_users" {
		t.Fatalf("expected removed user recording to stop, got %#v", stopper.stopped)
	}
	if _, ok := usersByLogin["bob"]; ok {
		t.Fatal("expected removed user to be absent after recovery")
	}
	if got := usersByLogin["alice"]; got.ID != "1" {
		t.Fatalf("expected recovered user cache, got %#v", got)
	}
}

type fakeUserResolver struct {
	resolved map[string]twitch.TwitchUser
	err      error
	calls    int
}

func (f *fakeUserResolver) ResolveUsers([]string) (map[string]twitch.TwitchUser, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return f.resolved, nil
}

type fakeRecordingStopper struct {
	stopped []string
}

func (f *fakeRecordingStopper) StopRecordingWithReason(user, reason string) {
	f.stopped = append(f.stopped, user+":"+reason)
}

type capturingEmitter struct {
	events []webhook.Event
}

func (c *capturingEmitter) Emit(_ context.Context, event webhook.Event) error {
	c.events = append(c.events, event)
	return nil
}

func (c *capturingEmitter) EmitCritical(ctx context.Context, event webhook.Event) error {
	return c.Emit(ctx, event)
}

func (c *capturingEmitter) Close(context.Context) error {
	return nil
}
