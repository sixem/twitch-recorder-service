# Twitch Recorder Service

A lightweight script that automatically records Twitch streams (using **Streamlink**) when users go live.

This script is intended to be a personal and easy-to-use alternative to more general recorders. It can simply be ran as a continous `systemd` service, and its minimalistic nature means you only need to maintain a simple userlist.

## What does it do?

* Monitors a list of usernames
* Periodically polls live status via the API
* Starts recording with **streamlink** _when_ a user goes live
* Stops automatically when the stream ends

## :page_facing_up: Requirements

* Go (binary-building)
* [Streamlink](https://github.com/streamlink/streamlink) installed and available in `PATH`
* [FFmpeg](https://ffmpeg.org/) (optional, for post-processing)
* Twitch API key

A Twitch API key can easily be created at [dev.twitch.tv/console](https://dev.twitch.tv/console)

You can use a dummy redirect URL for the Twitch application, e.g.: `http://localhost/`, as it's not actually required to be set up for simple API queries. Once created, keep note of the client ID and the secret.

These **environment variables** are required to be set in order to read the API keys:

* `TWITCH_CLIENT_ID`
* `TWITCH_CLIENT_SECRET`

## :gear: Configuration

Configuration is read from `twitch-recorder.conf`.

See [CONFIG.md](/CONFIG.md) for options, including optional post-processing via `ffmpeg`.

Recording filenames are controlled by the `streamlink_output_template` setting; see [TEMPLATES.md](/TEMPLATES.md) for supported tokens.

## :gear: Run as a systemd service (recommended)

If running a generic `systemd` installation, you can try using the setup script, which should automatically build and configure the service for you:

```bash
./setup.sh
# Or to run it with the recommended values set:
# ./setup.sh --dir /opt/twitch-recorder --env-file /etc/twitch-recorder.env --force
```

If you want to later update the script, simply pulling from source and running the setup script again (allowing a restart) should suffice.

#### ... Or to manually set it up as a service:

- First, build the binary: `go build -o twitch-recorder ./cmd/twitch-recorder`
- Copy the binary, `users.txt` and optional config file to a permanent directory. (e.g.: `/opt/twitch-recorder/`)

And to actually enable it as a service:

- Edit `twitch-recorder.service` to match your setup, as it'll assume `/opt/twitch-recorder` as the default location.
- Copy `twitch-recorder.service` into `/etc/systemd/system/`
- Create the `.env` file (as defined in the service file) with the required API key and secret
- Reload the daemon: `systemctl daemon-reload`
- Enable the service: `systemctl enable --now twitch-recorder`

## :hammer: Build and run manually

For simple testing, running within **tmux** or similar.

Do note that the environment variables still need to be present here, for example in an `.env` file.

```bash
go build -o twitch-recorder ./cmd/twitch-recorder
./twitch-recorder
```

## :speech_balloon: Contributions

Any suggestions or improvements are welcome.
