if [ ! -s "$HOME/AdGuardHome.yaml" ]; then
cat >"$HOME/AdGuardHome.yaml" <<CONFIG
schema_version: 35
http:
  address: 127.0.0.1:$DVE_HTTP_PORT
dns:
  bind_hosts:
    - 127.0.0.1
  port: $DVE_DNS_PORT
  upstream_dns:
    - 1.1.1.1
filtering:
  protection_enabled: true
  filtering_enabled: true
CONFIG
fi
exec /opt/package/AdGuardHome/AdGuardHome --no-check-update --work-dir "$HOME" --config "$HOME/AdGuardHome.yaml" --web-addr "127.0.0.1:$DVE_HTTP_PORT"
