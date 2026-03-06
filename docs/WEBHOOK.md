# Webhook Events

The webhook system is intended to be:

* Simple to configure
* Safe for recorder runtime (non-blocking)
* Useful for automation and UI state tracking

The recorder emits lifecycle events for service state, user list changes, recording transitions, and post-processing transitions.

## Quick setup

Enable webhooks in `twitch-recorder.conf`:

```ini
webhook_enabled=true
webhook_url=https://localhost/ingest
webhook_hmac_secret=change-me
webhook_retry_attempts=6
webhook_retry_base_delay=2000ms
```

Or via environment variables:

```bash
TWITCH_WEBHOOK_ENABLED=true
TWITCH_WEBHOOK_URL=https://localhost/ingest
TWITCH_WEBHOOK_HMAC_SECRET=change-me
TWITCH_WEBHOOK_RETRY_ATTEMPTS=6
TWITCH_WEBHOOK_RETRY_BASE_DELAY=2000ms
```

## Configuration keys and env vars

Config keys:

* `webhook_enabled` (bool, default `false`)
* `webhook_url` (string, required when enabled)
* `webhook_hmac_secret` (string, optional)
* `webhook_bearer_token` (string, optional)
* `webhook_retry_attempts` (int, default `6`, minimum `1`)
* `webhook_retry_base_delay` (duration, default `2000ms`)
* `webhook_enabled_events` (comma-separated list, optional allowlist)
* `webhook_disabled_events` (comma-separated list, optional denylist, takes precedence)
* `webhook_heartbeat_enabled` (bool, default `false`)
* `webhook_heartbeat_interval` (duration, default `30s`)

Heartbeat events require `webhook_enabled=true`.

Environment variables:

* `TWITCH_WEBHOOK_ENABLED`
* `TWITCH_WEBHOOK_URL`
* `TWITCH_WEBHOOK_HMAC_SECRET`
* `TWITCH_WEBHOOK_BEARER_TOKEN`
* `TWITCH_WEBHOOK_RETRY_ATTEMPTS`
* `TWITCH_WEBHOOK_RETRY_BASE_DELAY`
* `TWITCH_WEBHOOK_ENABLED_EVENTS`
* `TWITCH_WEBHOOK_DISABLED_EVENTS`
* `TWITCH_WEBHOOK_HEARTBEAT_ENABLED`
* `TWITCH_WEBHOOK_HEARTBEAT_INTERVAL`

## Envelope schema

Every webhook request body uses the same envelope:

```json
{
  "schema_version": "1.0",
  "event": "recording.started",
  "event_id": "evt_20260306T220102.123456789_7bc0f39e7b8a",
  "occurred_at": "2026-03-06T22:01:02.123456789Z",
  "source": {
    "service": "twitch-recorder",
    "version": "v0.0.0",
    "host": "recorder-01"
  },
  "correlation": {
    "recording_id": "alpha_2278956134_20260306T220102Z",
    "stream_id": "2278956134",
    "user_login": "alpha"
  },
  "data": {}
}
```

## HTTP headers and HMAC verification

Headers:

* `Content-Type: application/json`
* `X-Twitch-Recorder-Event`
* `X-Twitch-Recorder-Event-Id`
* `X-Twitch-Recorder-Timestamp`
* `X-Twitch-Recorder-Signature` (when `webhook_hmac_secret` is set)
* `Authorization: Bearer <token>` (when `webhook_bearer_token` is set)

Signature format:

* Header value: `sha256=<hex>`
* Signing payload: `<timestamp>.<event_id>.<raw_body_json>`
* Algorithm: `HMAC-SHA256`

## Retry behavior

Delivery tries immediately once. On failure:

* retries up to `webhook_retry_attempts`
* first wait is `webhook_retry_base_delay`
* each wait grows by `1.5x`
* maximum wait is `60s` (hard cap)

## Event catalog and examples

Events:

* `service.started`
* `service.stopping`
* `service.stopped`
* `users.reloaded`
* `recording.started`
* `recording.start_failed`
* `recording.stop_requested`
* `recording.exited`
* `postprocess.started`
* `postprocess.completed`
* `postprocess.failed`
* `recording.completed`
* `recording.failed`
* `service.heartbeat` (optional)

Example `recording.started` data:

```json
{
  "stage": "recording",
  "is_terminal": false,
  "user": {
    "id": "12345",
    "login": "alpha",
    "display_name": "Alpha"
  },
  "stream": {
    "id": "2278956134",
    "title": "Grinding ranked",
    "game_name": "Just Chatting",
    "started_at": "2026-03-06T21:59:10Z"
  },
  "recording": {
    "id": "alpha_2278956134_20260306T220102Z",
    "stream_id": "2278956134",
    "output_path": "/recordings/alpha/alpha-20260306220102.ts",
    "quality": "best",
    "pid": 18432,
    "started_at": "2026-03-06T22:01:02Z"
  }
}
```

Example terminal success `recording.completed` data:

```json
{
  "stage": "recording",
  "is_terminal": true,
  "user_login": "alpha",
  "recording_id": "alpha_2278956134_20260306T220102Z",
  "final_output_path": "/recordings/alpha/alpha-20260306220102.mp4",
  "duration_seconds": 7263,
  "postprocess_enabled": true
}
```

## Heartbeat payload and UI usage

When enabled, `service.heartbeat` emits a periodic state snapshot:

* active recordings
* active post-processing
* counts
* service uptime
* idle flag
