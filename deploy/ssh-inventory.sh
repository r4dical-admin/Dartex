#!/bin/sh
# Runs only after the fixed inventory identity has authenticated.
set -eu
umask 077
stamp=$(mktemp /ssh/activity/.inventory.XXXXXXXX)
if date -u '+%Y-%m-%dT%H:%M:%SZ' > "$stamp"; then
  mv -f "$stamp" /ssh/activity/inventory.last
else
  rm -f "$stamp"
fi
case "$1" in
  app) exec wget -qO- http://127.0.0.1:8080/binding ;;
  edge) exec /bin/hostname ;;
  *) exit 1 ;;
esac
