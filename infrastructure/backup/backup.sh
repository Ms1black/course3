#!/usr/bin/env bash
# PGDATABASE/PGHOST/PGUSER/PGPASSFILE select the source.
set -euo pipefail
umask 077
: "${PGDATABASE:?set the source database}" "${FILES_DIR:?set the source files directory}"
[[ -d "$FILES_DIR" && -r "$FILES_DIR" && -x "$FILES_DIR" ]] || { echo "Files directory inaccessible" >&2; exit 1; }
root=${BACKUP_DIR:-backups}
mkdir -p "$root"
stage=$(mktemp -d "$root/.partial.XXXXXXXX")
trap 'rm -rf "$stage"' EXIT
pg_dump --exclude-table-data=public.sessions --exclude-table-data=public.ai_consents -Fc --no-owner --no-acl -f "$stage/database.dump"
# Files are immutable UUID objects created before the metadata transaction commits.
mkdir "$stage/files"
for file in "$FILES_DIR"/*; do
  [[ -f "$file" && ! -L "$file" ]] || continue
  [[ ${file##*/} =~ ^[0-9a-fA-F-]{36}$ ]] || continue
  cp "$file" "$stage/files/"
done
(cd "$stage" && shasum -a 256 database.dump > SHA256SUMS)
target="$root/$(date -u +%Y%m%dT%H%M%SZ)-${stage##*.}"
mv "$stage" "$target"
trap - EXIT
echo "$target"
