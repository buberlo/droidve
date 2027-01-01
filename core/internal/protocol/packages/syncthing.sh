set -- /opt/package/syncthing-*/syncthing
if [ ! -s "$HOME/config.xml" ]; then
  "$1" generate --home="$HOME" --gui-user=admin --gui-password=- <.initial
  grep -q '<password>.' "$HOME/config.xml" || exit 1
  sed -i -e 's|<globalAnnounceEnabled>true|<globalAnnounceEnabled>false|' -e 's|<relaysEnabled>true|<relaysEnabled>false|' -e 's|<natEnabled>true|<natEnabled>false|' "$HOME/config.xml"
fi
grep -q '<password>.' "$HOME/config.xml" || exit 1
exec "$1" serve --home="$HOME" --gui-address="127.0.0.1:$DVE_HTTP_PORT" --no-browser --no-upgrade --no-restart
