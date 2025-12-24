# Twitch Recorder Service

Lightweight service that automatically records Twitch streams (using **Streamlink**) when users go live.

## What it does

* Monitors a list of usernames
* Periodically checks live status via the API
* Starts recording with streamlink _when_ a user goes live
* Stops automatically when the stream ends
* Intended to run continuously as a background service

## Requirements

* Go (binary-building)
* [Streamlink](https://github.com/streamlink/streamlink) installed and available in `PATH`
* Twitch API key

## Basic usage

* A `users.txt` file must exist in the working directory

  * One Twitch username per line
  * Empty lines are ignored
  * Lines starting with `#` or `;` are treated as comments
* API keys should be provided via environment variables (`.env` — see the example)
* Build the binary and run it

## Environment variables

**Required:**

* `TWITCH_CLIENT_ID`
* `TWITCH_CLIENT_SECRET`

**Optional:**

* `TWITCH_RECORD_DIR` (default: _recordings_)
* `TWITCH_STREAM_QUALITY` (default: _best_)

## Building and running

### Build and run manually

For simple testing, running within **tmux** or similar.

```bash
go build -o twitch-recorder .
./twitch-recorder
```

### Run as a system service (systemd)

This'll set it up as a service, so that it is always running.

1. First, build the binary: `go build -o twitch-recorder .`
2. Copy the binary, `users.txt` and optional config file to a permanent directory. (e.g.: `/opt/twitch-recorder`)
4. Create the `.env` file with the required API key and secret
5. Run `systemctl daemon-reload` to reload the daemon
6. Run `systemctl enable --now twitch-recorder` to add it as an active service.

Any logs can now be viewed with `journalctl -u twitch-recorder -f`.

After this, it should:

* Start the service automatically on boot
* Changes to `users.txt` will be picked up automatically
* When a stream goes live, recording will starts
* When the stream ends, recording will stop
