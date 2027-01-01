if [ ! -s passwords ]; then
    printf 'admin:%s\n' "$(cat .initial)" > passwords.tmp
    mosquitto_passwd -U passwords.tmp
    mv passwords.tmp passwords
fi
cat >broker.conf <<CONFIG
listener $DVE_HTTP_PORT 127.0.0.1
allow_anonymous false
password_file $HOME/passwords
persistence true
persistence_location $HOME/
log_dest stdout
CONFIG
exec mosquitto -c "$HOME/broker.conf"
