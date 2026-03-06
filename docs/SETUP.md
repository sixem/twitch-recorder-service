# Setup Guide

This guide covers both setup paths:

* Automatic setup via `setup.sh` (recommended)
* Manual systemd setup

It also includes a simple local run path for quick testing.

## Requirements

* Go (for building the binary)
* [Streamlink](https://github.com/streamlink/streamlink) in `PATH`
* [FFmpeg](https://ffmpeg.org/) in `PATH` (optional, for post-processing)
* Twitch API credentials:
  * `TWITCH_CLIENT_ID`
  * `TWITCH_CLIENT_SECRET`

## Option A: Automatic setup with `setup.sh` (recommended)

From the repository root:

```bash
./setup.sh
```

Common explicit form:

```bash
./setup.sh --dir /opt/twitch-recorder --env-file /etc/twitch-recorder.env --force
```

What this does:

* Builds `twitch-recorder`
* Copies runtime files to your install directory
* Installs/updates `twitch-recorder.service`
* Creates or updates the environment file
* Reloads and restarts the service when needed

After setup:

```bash
systemctl status twitch-recorder
journalctl -u twitch-recorder -f
```

## Option B: Manual systemd setup

### 1. Build the binary

```bash
go build -o twitch-recorder ./cmd/twitch-recorder
```

### 2. Prepare install directory

Example directory:

```bash
sudo mkdir -p /opt/twitch-recorder
```

Copy required files:

* `twitch-recorder` (binary)
* `users.txt`
* `twitch-recorder.conf` (optional, but recommended)

### 3. Configure environment variables

Create an env file (example: `/etc/twitch-recorder.env`) with:

```bash
TWITCH_CLIENT_ID=your_client_id
TWITCH_CLIENT_SECRET=your_client_secret
```

Optional webhook and post-process settings are documented in:

* [CONFIG.md](./CONFIG.md)
* [WEBHOOK.md](./WEBHOOK.md)

### 4. Install service unit

1. Edit `twitch-recorder.service` paths to match your install.
2. Copy it to `/etc/systemd/system/twitch-recorder.service`.

Then:

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now twitch-recorder
```

### 5. Validate runtime

```bash
systemctl status twitch-recorder
journalctl -u twitch-recorder -f
```

## Local run (no systemd)

For quick local testing:

```bash
go build -o twitch-recorder ./cmd/twitch-recorder
./twitch-recorder
```

Make sure required environment variables are present before running.

## Updating an existing installation

Recommended path:

1. Pull latest source.
2. Re-run `setup.sh` (with your previous flags).
3. Confirm service status and logs.

## Related docs

* [CONFIG.md](./CONFIG.md)
* [TEMPLATES.md](./TEMPLATES.md)
* [WEBHOOK.md](./WEBHOOK.md)
* [TEST.md](./TEST.md)
