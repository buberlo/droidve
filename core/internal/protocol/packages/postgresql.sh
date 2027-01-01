export PATH=/usr/lib/postgresql/17/bin:$PATH
if ! getent passwd "$(id -u)" >/dev/null; then
    printf 'postgres:x:%s:%s:PostgreSQL:%s:/bin/sh\n' "$(id -u)" "$(id -g)" "$HOME" >> /etc/passwd
fi
if [ ! -f data/PG_VERSION ]; then
    initdb -D data -U postgres --auth=scram-sha-256 --pwfile=.initial --locale=C --encoding=UTF8 --no-instructions
fi
if [ "${DVE_PHOTO_DB:-}" = yes ] && [ ! -f .photo-db ]; then
    # Android can deny filesystem sockets under the guest root. Use the same
    # loopback-only SCRAM endpoint for bootstrap and normal operation.
    pg_ctl -D data -l "$HOME/bootstrap.log" -o "-h 127.0.0.1 -k '' -p $DVE_HTTP_PORT -c dynamic_shared_memory_type=mmap" -w start
    trap 'pg_ctl -D data -m fast -w stop >/dev/null 2>&1 || :' EXIT
    PGPASSWORD=$(cat .initial)
    export PGPASSWORD PGHOST=127.0.0.1 PGPORT="$DVE_HTTP_PORT" PGUSER=postgres
    if ! psql -d postgres -Atc "select 1 from pg_database where datname='immich'" | grep -q '^1$'; then
        createdb immich
    fi
    psql -d immich -v ON_ERROR_STOP=1 -c "CREATE EXTENSION IF NOT EXISTS vector"
    pg_ctl -D data -w stop
    trap - EXIT
    unset PGPASSWORD PGHOST PGPORT PGUSER
    touch .photo-db
fi
# Immich opens separate application and worker pools during startup.
# Leave capacity for health checks and maintenance on its dedicated DB.
connections=12
if [ "${DVE_PHOTO_DB:-}" = yes ]; then connections=32; fi
exec postgres -D data -p "$DVE_HTTP_PORT" -h 127.0.0.1 -k '' -c shared_buffers=16MB -c max_connections="$connections" -c dynamic_shared_memory_type=mmap
