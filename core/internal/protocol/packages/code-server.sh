PASSWORD=$(cat .initial)
export PASSWORD
exec /opt/package/code-server-*/bin/code-server --bind-addr "127.0.0.1:$DVE_HTTP_PORT" --disable-telemetry --disable-update-check --user-data-dir "$HOME/profile" /srv/files
