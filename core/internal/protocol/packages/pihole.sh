FTLCONF_webserver_api_password=$(cat "$HOME/.initial")
: "${FTLCONF_webserver_api_password:?Missing Pi-hole administrator password}"
export FTLCONF_webserver_api_password
export FTLCONF_dns_port="$DVE_DNS_PORT" FTLCONF_dns_interface=lo FTLCONF_dns_listeningMode=BIND FTLCONF_dns_upstreams=1.1.1.1 FTLCONF_webserver_port="127.0.0.1:$DVE_HTTP_PORT" FTLCONF_misc_privacylevel=3
mkdir -p /etc/pihole /var/log/pihole /run/pihole
if [ ! -f /etc/pihole/gravity.db ]; then
 /opt/droidve-pihole/pihole-FTL sqlite3 /etc/pihole/gravity.db < /etc/.pihole/advanced/Templates/gravity.db.sql
fi
exec /opt/droidve-pihole/pihole-FTL no-daemon
