package webhook

import "strings"

// EventFilter controls which events are sent.
type EventFilter struct {
	allow map[string]struct{}
	deny  map[string]struct{}
}

// NewEventFilter builds a filter from allow/deny lists.
func NewEventFilter(allow, deny []string) EventFilter {
	return EventFilter{
		allow: buildFilterSet(allow),
		deny:  buildFilterSet(deny),
	}
}

// Allows reports whether eventName should be sent.
func (f EventFilter) Allows(eventName string) bool {
	name := strings.ToLower(strings.TrimSpace(eventName))
	if name == "" {
		return false
	}
	if _, denied := f.deny[name]; denied {
		return false
	}
	if len(f.allow) == 0 {
		return true
	}
	_, allowed := f.allow[name]
	return allowed
}

func buildFilterSet(values []string) map[string]struct{} {
	if len(values) == 0 {
		return nil
	}
	out := make(map[string]struct{}, len(values))
	for _, value := range values {
		name := strings.ToLower(strings.TrimSpace(value))
		if name == "" {
			continue
		}
		out[name] = struct{}{}
	}
	return out
}
