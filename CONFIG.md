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
* See `TEMPLATES.md` for supported tokens and formatting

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
