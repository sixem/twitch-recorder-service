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

* Build the binary
* Copy the binary, `users.txt`, and optional config file to a permanent directory (recommended: `/opt/twitch-recorder`)
* Create the `.env` file with the required API key and secret
* Copy `twitch-recorder.service` to `/etc/systemd/system/`
* Run `systemctl daemon-reload`
* Run `systemctl enable --now twitch-recorder`
* View any logs with `journalctl -u twitch-recorder -f`

**This will:**

* Start the service automatically on boot
* Changes to users.txt are picked up automatically
* When a stream goes live, recording starts
* When the stream ends, recording stops

