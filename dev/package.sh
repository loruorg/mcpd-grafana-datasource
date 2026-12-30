#!/bin/sh
# Packs dist/ as Grafana wants it: one folder named after the plugin, with
# backends that can be started. Writes <id>-<version>.zip and its SHA-1.
set -eu
cd "$(dirname "$0")/.."

field() { sed -n "s/^ *\"$1\": \"\([^\"]*\)\".*/\1/p" dist/plugin.json | head -n 1; }
id=$(field id)
version=$(field version)
archive="$id-$version.zip"

work=$(mktemp -d)
trap 'rm -r "$work"' EXIT
cp -R dist "$work/$id"
chmod 755 "$work/$id"/gpx_*
rm -f "$archive"
(cd "$work" && zip -qr - "$id") > "$archive"
sha1sum "$archive" | cut -d ' ' -f 1 > "$archive.sha1"
echo "$archive $(cat "$archive.sha1")"
