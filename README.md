# Twitch Recorder Service

A lightweight script that automatically records Twitch streams (using **Streamlink**) when users go live.

This is intended to be ran as a continous `systemd` service.

## :grey_question: What it does

* Monitors a list of usernames
* Periodically polls live status via the API
* Starts recording with **streamlink** _when_ a user goes live
* Stops automatically when the stream ends

## :ledger: Requirements

* Go (binary-building)
* [Streamlink](https://github.com/streamlink/streamlink) installed and available in `PATH`
* Twitch API key

A Twitch API key can easily be created at [dev.twitch.tv/console](https://dev.twitch.tv/console).

You can use a dummy redirect URL for the Twitch application, e.g.: `http://localhost/`, as it's not actually required to be set up for simple API queries. Once created, keep note of the client ID and the secret.

Some **environment variables** are also required to be set, mainly in order to read API keys:

Required:

* `TWITCH_CLIENT_ID`
* `TWITCH_CLIENT_SECRET`

Optional:

* `TWITCH_RECORD_DIR` (default: `recordings`)
* `TWITCH_STREAM_QUALITY` (default: `best`)

## :hammer: Build and run manually

For simple testing, running within **tmux** or similar.

Note that the environment variables will still need to be present here, for example in an `.env` file.

```bash
go build -o twitch-recorder .
./twitch-recorder
```

## :gear: Run as a system service (systemd)

If running a generic `systemd` installation, you can try using the setup script, which should automatically build and configure the service:

```bash
./setup.sh
# Or to run it with the recommended values set:
# ./setup.sh --dir /opt/twitch-recorder --env-file /etc/twitch-recorder.env --force
```

If you want to later update the script, simply pulling from source and running the setup script again should suffice.

#### ... Or to manually set it up as a service:

1. First, build the binary: `go build -o twitch-recorder .`
2. Copy the binary, `users.txt` and optional config file to a permanent directory. (e.g.: `/opt/twitch-recorder/`)

And to actually enable it as a service:

1. Edit `twitch-recorder.service` to match your setup, as it'll assume `/opt/twitch-recorder` as the default location.
2. Copy `twitch-recorder.service` into `/etc/systemd/system/`
3. Create the `.env` file with the required API key and secret
4. Reload daemon: `systemctl daemon-reload`
5. Enable it as a service: `systemctl enable --now twitch-recorder`

Once set up as a `systemd` script, it should:

* Start the service automatically on boot
* Changes to `users.txt` will be picked up automatically
* When a stream goes live, recording will start
* When the stream ends, recording will stop

## Contributions

Any suggestions or improvements are welcome.
