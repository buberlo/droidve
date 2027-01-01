if [ ! -f app.db ]; then
  rm -f bootstrap.db
  /opt/package/filebrowser -d bootstrap.db config init --root /srv/files
  /opt/package/filebrowser -d bootstrap.db users add admin "$(cat .initial)" --perm.admin
  mv bootstrap.db app.db
fi
rm -f .initial
exec /opt/package/filebrowser -d app.db --address 127.0.0.1 --port "$DVE_HTTP_PORT" --root /srv/files
