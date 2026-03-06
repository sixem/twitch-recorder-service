package webhook

import "testing"

func TestEventFilterAllowAndDeny(t *testing.T) {
	filter := NewEventFilter(
		[]string{"recording.started", "recording.completed"},
		[]string{"recording.started"},
	)

	if filter.Allows("recording.started") {
		t.Fatalf("expected deny list to override allow list")
	}
	if !filter.Allows("recording.completed") {
		t.Fatalf("expected explicitly allowed event to pass")
	}
	if filter.Allows("recording.failed") {
		t.Fatalf("expected non-allowed event to fail when allow list is set")
	}
}

func TestEventFilterDefaultAllow(t *testing.T) {
	filter := NewEventFilter(nil, nil)
	if !filter.Allows("service.started") {
		t.Fatalf("expected all events to pass when allow list is empty")
	}
}
