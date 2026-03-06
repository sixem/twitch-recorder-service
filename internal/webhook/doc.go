// Package webhook provides webhook event models and a lightweight sender.
//
// The sender is designed to keep recorder flow non-blocking:
// events are queued opportunistically and dropped when the sender is busy.
package webhook
