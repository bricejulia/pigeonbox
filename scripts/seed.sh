#!/bin/sh
# Create an inbox and send the test fixtures to a running pigeonbox over SMTP.
# Usage: scripts/seed.sh [inbox-name]   (server must be running, e.g. `make dev`)
set -eu

name=${1:-seed-$(date +%s)}
addr=${PIGEONBOX_SMTP_ADDR:-:1025}
case $addr in :*) smtp=localhost$addr ;; *) smtp=$addr ;; esac

creds=$(go run ./cmd/pigeonbox inbox create "$name")
user=$(printf '%s\n' "$creds" | sed -n 's/^Username: *//p')
pass=$(printf '%s\n' "$creds" | sed -n 's/^Password: *//p')

for f in internal/mail/testdata/*.eml; do
	if curl -sS "smtp://$smtp" --user "$user:$pass" \
		--mail-from noreply@app.test --mail-rcpt bob@example.com \
		--upload-file "$f"; then
		echo "sent  $f"
	else
		echo "FAIL  $f" >&2
	fi
done

printf '\n%s\n' "$creds"
