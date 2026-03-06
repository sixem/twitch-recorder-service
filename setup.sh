#!/usr/bin/env bash
set -euo pipefail
IFS=$'\n\t'

INSTALL_DIR=${INSTALL_DIR:-/opt/twitch-recorder}
ENV_FILE=${ENV_FILE:-/etc/twitch-recorder.env}
SERVICE_FILE=${SERVICE_FILE:-/etc/systemd/system/twitch-recorder.service}
FORCE=0

usage() {
	cat <<'EOF'
Usage: ./setup.sh [--dir DIR] [--env-file PATH] [--force]

Options:
  --dir DIR        Install directory (default: /opt/twitch-recorder)
  --env-file PATH  Environment file for systemd (default: /etc/twitch-recorder.env)
  --force          Overwrite existing config/users/service/env files
EOF
}

info() {
	printf '%s\n' "$*"
}

warn() {
	printf 'warning: %s\n' "$*" >&2
}

fail() {
	printf 'error: %s\n' "$*" >&2
	exit 1
}

require_cmd() {
	command -v "$1" >/dev/null 2>&1 || fail "missing dependency: $1 (install it and retry)"
}

run_root() {
	if [[ ${EUID} -eq 0 ]]; then
		"$@"
	else
		sudo "$@"
	fi
}

escape_env_value() {
	local value=$1
	value=${value//\\/\\\\}
	value=${value//\"/\\\"}
	printf '%s' "$value"
}

while [[ $# -gt 0 ]]; do
	case "$1" in
		--dir)
			[[ $# -ge 2 ]] || fail "--dir requires a path"
			INSTALL_DIR=$2
			shift 2
			;;
		--env-file)
			[[ $# -ge 2 ]] || fail "--env-file requires a path"
			ENV_FILE=$2
			shift 2
			;;
		--force)
			FORCE=1
			shift
			;;
		-h|--help)
			usage
			exit 0
			;;
		*)
			fail "unknown argument: $1"
			;;
	esac
done

[[ -f "go.mod" && -f "cmd/twitch-recorder/main.go" ]] || fail "run this script from the repo root"

require_cmd go
require_cmd streamlink
require_cmd systemctl

if [[ ${EUID} -ne 0 ]]; then
	require_cmd sudo
fi

build_dir=$(mktemp -d)
trap 'rm -rf "$build_dir"' EXIT

# Track whether the service was running before we made changes so we only
# prompt for a restart in that case (avoids the initial setup prompt).
service_was_running=0
if run_root systemctl is-active --quiet twitch-recorder >/dev/null 2>&1; then
	service_was_running=1
fi

info "Building twitch-recorder..."
go build -o "$build_dir/twitch-recorder" ./cmd/twitch-recorder || fail "go build failed"

info "Installing to $INSTALL_DIR"
run_root install -d -m 0755 "$INSTALL_DIR"
run_root install -m 0755 "$build_dir/twitch-recorder" "$INSTALL_DIR/twitch-recorder"

if [[ -f "$INSTALL_DIR/twitch-recorder.conf" && $FORCE -ne 1 ]]; then
	warn "config exists, skipping: $INSTALL_DIR/twitch-recorder.conf"
else
	run_root install -m 0644 "./twitch-recorder.conf" "$INSTALL_DIR/twitch-recorder.conf"
fi

if [[ -f "$INSTALL_DIR/users.txt" && $FORCE -ne 1 ]]; then
	warn "users.txt exists, skipping: $INSTALL_DIR/users.txt"
else
	run_root install -m 0644 /dev/null "$INSTALL_DIR/users.txt"
fi

run_root install -d -m 0755 "$(dirname "$ENV_FILE")"

if [[ -f "$ENV_FILE" && $FORCE -ne 1 ]]; then
	warn "env file exists, skipping: $ENV_FILE (edit it manually if needed)"
else
	TWITCH_CLIENT_ID=${TWITCH_CLIENT_ID:-}
	TWITCH_CLIENT_SECRET=${TWITCH_CLIENT_SECRET:-}
	STREAMLINK_TWITCH_API_HEADER=${STREAMLINK_TWITCH_API_HEADER:-}

	if [[ -z "$TWITCH_CLIENT_ID" ]]; then
		if [[ ! -t 0 ]]; then
			fail "TWITCH_CLIENT_ID is required (set it in the environment and re-run)"
		fi
		read -r -p "Twitch client ID: " TWITCH_CLIENT_ID
	fi

	if [[ -z "$TWITCH_CLIENT_SECRET" ]]; then
		if [[ ! -t 0 ]]; then
			fail "TWITCH_CLIENT_SECRET is required (set it in the environment and re-run)"
		fi
		read -r -s -p "Twitch client secret: " TWITCH_CLIENT_SECRET
		printf '\n'
	fi

	if [[ -z "$STREAMLINK_TWITCH_API_HEADER" && -t 0 ]]; then
		read -r -p "Optional Streamlink OAuth header (leave blank to skip): " STREAMLINK_TWITCH_API_HEADER
	fi

	[[ -n "$TWITCH_CLIENT_ID" ]] || fail "client ID cannot be empty"
	[[ -n "$TWITCH_CLIENT_SECRET" ]] || fail "client secret cannot be empty"

	tmp_env=$(mktemp)
	chmod 600 "$tmp_env"
	{
		printf 'TWITCH_CLIENT_ID="%s"\n' "$(escape_env_value "$TWITCH_CLIENT_ID")"
		printf 'TWITCH_CLIENT_SECRET="%s"\n' "$(escape_env_value "$TWITCH_CLIENT_SECRET")"
		if [[ -n "$STREAMLINK_TWITCH_API_HEADER" ]]; then
			printf 'STREAMLINK_TWITCH_API_HEADER="%s"\n' "$(escape_env_value "$STREAMLINK_TWITCH_API_HEADER")"
		fi
	} > "$tmp_env"

	run_root install -m 0600 "$tmp_env" "$ENV_FILE"
	rm -f "$tmp_env"
	info "Wrote env file: $ENV_FILE"
fi

service_tmp=$(mktemp)
cat > "$service_tmp" <<EOF
[Unit]
Description=Twitch Recorder Service
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
WorkingDirectory=$INSTALL_DIR
ExecStart=$INSTALL_DIR/twitch-recorder
Restart=always
RestartSec=2
EnvironmentFile=-$ENV_FILE
StandardOutput=journal
StandardError=journal

[Install]
WantedBy=multi-user.target
EOF

if [[ -f "$SERVICE_FILE" && $FORCE -ne 1 ]]; then
	warn "service exists, skipping: $SERVICE_FILE (edit it manually if needed)"
else
	run_root install -m 0644 "$service_tmp" "$SERVICE_FILE"
	info "Wrote service file: $SERVICE_FILE"
fi
rm -f "$service_tmp"

run_root systemctl daemon-reload
run_root systemctl enable --now twitch-recorder

if [[ $service_was_running -eq 1 ]] && run_root systemctl is-active --quiet twitch-recorder; then
	if [[ -t 0 ]]; then
		read -r -p "twitch-recorder is running. Restart now? [y/N] " reply
		case "${reply}" in
			[yY]|[yY][eE][sS])
				run_root systemctl restart twitch-recorder
				info "Service restarted."
				;;
			*)
				info "Skipped restart. You can run: systemctl restart twitch-recorder"
				;;
		esac
	else
		info "Service is running. Restart it to pick up changes."
	fi
fi

info "Done."
info "Edit $INSTALL_DIR/users.txt to add channels, then check logs with:"
info "  journalctl -u twitch-recorder -f"
