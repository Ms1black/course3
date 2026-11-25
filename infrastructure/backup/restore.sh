#!/usr/bin/env bash
# Always creates a NEW database. Never overwrites an existing instance.
set -euo pipefail
umask 077
: "${1:?backup directory}" "${PGDATABASE:?new database name}" "${FILES_DIR:?new files directory}"
[[ ! -e "$FILES_DIR" ]] || { echo 'Destination directory exists' >&2; exit 1; }
(cd "$1" && shasum -a 256 -c SHA256SUMS)
mkdir -p "$(dirname "$FILES_DIR")"
stage=$(mktemp -d "$(dirname "$FILES_DIR")/.restore.XXXXXXXX")
trap 'rm -rf "$stage"' EXIT
createdb -- "$PGDATABASE"
# Older archives may contain sessions and grants revoked since the backup.
pg_restore --list "$1/database.dump" | awk '!/ TABLE DATA public (sessions|ai_consents) /' > "$stage/.toc"
pg_restore --use-list="$stage/.toc" --single-transaction --exit-on-error --no-owner --no-acl --dbname="$PGDATABASE" "$1/database.dump"
psql -XAt -v ON_ERROR_STOP=1 -F ' ' -c "SELECT storage_key,encode(sha256,'hex') FROM documents" > "$stage/.manifest"
while read -r key hash; do
  src="$1/files/$key"
  [[ -f "$src" && ! -L "$src" ]] || { echo 'Document missing' >&2; exit 1; }
  cp "$src" "$stage/$key"
  (cd "$stage" && echo "$hash  $key" | shasum -a 256 -c - >/dev/null)
done < "$stage/.manifest"
rm "$stage/.manifest" "$stage/.toc"
mv "$stage" "$FILES_DIR"
trap - EXIT
