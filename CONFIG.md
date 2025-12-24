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

* Output template passed to `streamlink --output`
* Default: `{id}-{time:%Y%m%d%H%M%S}.ts`

### `streamlink_config_path` (string)

* Path to Streamlink config file
* Default: `${XDG_CONFIG_HOME:-$HOME/.config}/streamlink/config`

### `streamlink_twitch_api_header` (string)

* Optional OAuth header for Streamlink
* Example: `Authorization=OAuth <token>`
