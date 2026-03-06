# Configuration

This service reads the `twitch-recorder.conf` from its directory (default: `/opt/twitch-recorder/`).

## Options

### `record_dir` (string)

* Base recordings directory
* Default: `recordings`

### `record_subdir_per_user` (bool)

* Create a subfolder per username
* Default: `true`

### `poll_interval` (duration)

* Polling interval (e.g. `30s`, `2m`)
* Default: `60s`

### `streamlink_quality` (string)

* Streamlink quality (e.g. `best`)
* Default: `best`

### `streamlink_output_template` (string)

* Recording filename template expanded by the recorder (not Streamlink)
* `.ts` is enforced regardless of the extension in the template
* Default: `{user}-{time:%Y%m%d%H%M%S}`
* See [TEMPLATES.md](./TEMPLATES.md) for supported tokens and formatting

### `streamlink_config_path` (string)

* Path to Streamlink config file
* Default: `${XDG_CONFIG_HOME:-$HOME/.config}/streamlink/config`

### `streamlink_twitch_api_header` (string)

* Optional OAuth header for Streamlink
* Example: `Authorization=OAuth <token>`

### `postprocess_enabled` (bool)

* Enable post-processing via `ffmpeg`
* Default: `false`
* The recorder keeps the `.ts` file if `ffmpeg` is missing or the remux fails.

### `postprocess_format` (string)

* Output container/extension for post-processing
* Default: `mp4`
* Uses stream copy (no re-encode)

### `ffmpeg_path` (string)

* Optional path to the `ffmpeg` binary
* Default: unset (uses `PATH`)

## Webhooks

Webhook settings are optional and disabled by default.

### `webhook_enabled` (bool)

* Enable webhook delivery
* Default: `false`

### `webhook_url` (string)

* Target webhook endpoint
* Required when `webhook_enabled=true`
* Supports `http` and `https`

### `webhook_hmac_secret` (string)

* Shared secret for payload signing (HMAC SHA256)
* Default: unset (no signature header)

### `webhook_bearer_token` (string)

* Optional bearer token for `Authorization` header
* Default: unset

### `webhook_retry_attempts` (int)

* Number of delivery attempts (including first attempt)
* Default: `6`
* Minimum: `1`

### `webhook_retry_base_delay` (duration)

* Initial delay between retries
* Default: `2000ms`
* Retry delay grows by `1.5x` each attempt, capped internally at `60s`

### `webhook_enabled_events` (string)

* Optional comma-separated allowlist of event names
* Default: empty (all events allowed)

### `webhook_disabled_events` (string)

* Optional comma-separated denylist of event names
* Default: empty
* Denylist takes precedence over allowlist

### `webhook_heartbeat_enabled` (bool)

* Emit periodic full-state heartbeat snapshots
* Default: `false`
* Requires `webhook_enabled=true`

### `webhook_heartbeat_interval` (duration)

* Interval for `service.heartbeat` events when enabled
* Default: `30s`

For envelope schema, event names, and signature headers, see [WEBHOOK.md](./WEBHOOK.md).
