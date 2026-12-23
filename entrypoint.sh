#!/bin/sh
set -e

mkdir -p /app/data 2>/dev/null || true

exec /bin/telegram-monitor "$@"
