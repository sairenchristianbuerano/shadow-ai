#!/usr/bin/env bash
# Sign one Windows binary with jsign. Usage: sign-windows.sh FILE
# Reads JSIGN_JAR, WINDOWS_SIGN_STORETYPE, WINDOWS_SIGN_KEYSTORE and
# WINDOWS_SIGN_ALIAS. Optional: WINDOWS_SIGN_STOREPASS, WINDOWS_SIGN_TSAURL.
# The password is passed by variable name, never on the command line.
set -euo pipefail

[ $# -eq 1 ] || { echo "usage: sign-windows.sh FILE" >&2; exit 2; }
for name in JSIGN_JAR WINDOWS_SIGN_STORETYPE WINDOWS_SIGN_KEYSTORE WINDOWS_SIGN_ALIAS; do
  if [ -z "${!name:-}" ]; then
    echo "sign-windows: $name is not set" >&2
    exit 1
  fi
done

args=(--storetype "$WINDOWS_SIGN_STORETYPE" --keystore "$WINDOWS_SIGN_KEYSTORE" --alias "$WINDOWS_SIGN_ALIAS")
if [ -n "${WINDOWS_SIGN_STOREPASS:-}" ]; then
  args+=(--storepass env:WINDOWS_SIGN_STOREPASS)
fi
if [ -n "${WINDOWS_SIGN_TSAURL:-}" ]; then
  args+=(--tsaurl "$WINDOWS_SIGN_TSAURL" --tsmode RFC3161)
fi

java -jar "$JSIGN_JAR" "${args[@]}" "$1"
