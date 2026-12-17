#!/bin/sh
set -eu

secrets_dir="/tmp/alertmanager-secrets"
mkdir -p "$secrets_dir"

if [ -z "${TELEGRAM_BOT_TOKEN:-}" ]; then
  echo "TELEGRAM_BOT_TOKEN is empty; set it in .env to receive Telegram notifications" >&2
  exit 1
fi
if [ -z "${TELEGRAM_CHAT_ID:-}" ]; then
  echo "TELEGRAM_CHAT_ID is empty; set it in .env to receive Telegram notifications" >&2
  exit 1
fi

umask 077
printf '%s' "$TELEGRAM_BOT_TOKEN" > "$secrets_dir/telegram_bot_token"
printf '%s' "$TELEGRAM_CHAT_ID" > "$secrets_dir/telegram_chat_id"

exec /bin/alertmanager \
  --config.file=/etc/alertmanager/alertmanager.yml \
  --storage.path=/alertmanager \
  "$@"
