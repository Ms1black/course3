#!/usr/bin/env bash
# Isolated cluster; requires PostgreSQL command-line tools.
set -euo pipefail
umask 077
base=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d /tmp/yrestore.XXXXXXXX)
export PGHOST="$tmp" PGPORT=55478 PGUSER=y PGDATABASE=postgres FILES_DIR="$tmp/documents" BACKUP_DIR="$tmp/backups"
initdb -D "$tmp/db" -A trust -U y >/dev/null
pg_ctl -D "$tmp/db" -l "$tmp/pg.log" -o "-h '' -k $tmp -p $PGPORT" start >/dev/null
trap 'pg_ctl -D "$tmp/db" stop >/dev/null; rm -rf "$tmp"' EXIT
for migration in "$base"/../../apps/api/migrations/*.up.sql; do psql -Xq -v ON_ERROR_STOP=1 -f "$migration"; done
mkdir "$FILES_DIR"
key=$(psql -XAtc 'select gen_random_uuid()')
cp "$base/../../apps/api/tests/testdata/text.pdf" "$FILES_DIR/$key"
hash=$(shasum -a 256 "$FILES_DIR/$key" | cut -d' ' -f1)
size=$(wc -c < "$FILES_DIR/$key")
psql -Xq -v ON_ERROR_STOP=1 <<SQL
WITH u AS (INSERT INTO users(email,password_hash) VALUES('restore@example.test','fixture') RETURNING id),
t AS (INSERT INTO tasks(user_id,title) SELECT id,'Restore drill' FROM u RETURNING id,user_id)
INSERT INTO documents(user_id,task_id,filename_display,storage_key,media_type,size_bytes,sha256)
SELECT user_id,id,'fixture.pdf','$key','application/pdf',$size,decode('$hash','hex') FROM t;
INSERT INTO sessions(user_id,token_hash,expires_at) SELECT id,decode(repeat('ab',32),'hex'),now()+interval '1 hour' FROM users;
INSERT INTO ai_consents(user_id,granted_at) SELECT id,now() FROM users;
SQL
backup=$("$base/backup.sh")
if pg_restore --list "$backup/database.dump" | grep -E ' TABLE DATA public (sessions|ai_consents) '; then exit 1; fi
# Exercise backward compatibility with a snapshot containing both tables.
legacy="$tmp/legacy"
mkdir "$legacy"
cp -R "$backup/files" "$legacy/"
pg_dump -Fc -f "$legacy/database.dump"
(cd "$legacy" && shasum -a 256 database.dump > SHA256SUMS)
PGDATABASE=legacy_restored FILES_DIR="$tmp/legacy-files" "$base/restore.sh" "$legacy"
[[ $(PGDATABASE=legacy_restored psql -XAtc 'SELECT (SELECT count(*) FROM sessions)+(SELECT count(*) FROM ai_consents)') == 0 ]]
export PGDATABASE=restored FILES_DIR="$tmp/restored-files"
"$base/restore.sh" "$backup"
[[ $(psql -XAtc "SELECT count(*) FROM tasks t JOIN documents d ON t.id=d.task_id WHERE t.title='Restore drill'") == 1 ]]
cmp "$FILES_DIR/$key" "$base/../../apps/api/tests/testdata/text.pdf"
echo 'Restored task and PDF verified'
