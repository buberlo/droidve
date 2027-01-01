#!/bin/sh
set -eu

uid=$(id -u)
if [ "$uid" = 0 ]; then
    echo "Gitea refuses to run as root. Use a non-root host user and --fakeroot 0." >&2
    exit 1
fi
export GITEA_WORK_DIR=/var/lib/gitea
export HOME="$GITEA_WORK_DIR"
cd "$GITEA_WORK_DIR"
mkdir -p custom/conf data log repositories

# Android app UIDs vary by installation. Gitea also looks up its user via NSS.
if ! RUN_USER=$(id -un 2>/dev/null); then
    RUN_USER=gitea
    sed -i "s/^gitea:x:[0-9]*:[0-9]*:/gitea:x:$uid:$(id -g):/" /etc/passwd
fi
export USER="$RUN_USER" LOGNAME="$RUN_USER"
config=/var/lib/gitea/custom/conf/app.ini
if [ ! -f "$config" ]; then
    old_umask=$(umask)
    umask 077
    secret=$(openssl rand -hex 32)
    token=$(openssl rand -hex 64)
    cat > "$config.tmp" <<EOF
APP_NAME = DroidVE Gitea
RUN_MODE = prod
RUN_USER = $RUN_USER
WORK_PATH = $GITEA_WORK_DIR

[security]
INSTALL_LOCK = true
SECRET_KEY = $secret
INTERNAL_TOKEN = $token

[service]
DISABLE_REGISTRATION = true

[database]
DB_TYPE = sqlite3
PATH = /var/lib/gitea/data/gitea.db

[repository]
ROOT = /var/lib/gitea/repositories

[server]
HTTP_ADDR = 127.0.0.1
HTTP_PORT = ${GITEA_HTTP_PORT:-13001}
DISABLE_SSH = true
OFFLINE_MODE = true

[log]
MODE = console
LEVEL = Info
EOF
    mv "$config.tmp" "$config"
    umask "$old_umask"
fi
# A newly provisioned server must have an owner before accepting requests.
if [ -f .initial ]; then
    /opt/gitea/gitea migrate --config "$config"
    # A previous invocation may have committed the account just before exit.
    # Only accept a single active bootstrap administrator. Never reset a password.
    admins=$(/opt/gitea/gitea admin user list --admin --config "$config")
    owner=$(printf '%s\n' "$admins" | awk '
        $1 == "ID" && $2 == "Username" && $3 == "Email" && $4 == "IsActive" { header++; next }
        $1 ~ /^[0-9]+$/ { count++; if ($1 == 1 && $2 == "server-admin" && $3 == "admin@droidve.invalid" && $4 == "true" && NF == 4) matchOwner++ }
        END {
            if (header != 1) exit 1
            if (!count) print "new"
            else if (count == 1 && matchOwner == 1) print "resume"
            else exit 1
        }') || { echo "Gitea administrator setup needs review." >&2; exit 1; }
    if [ "$owner" = new ]; then
        /opt/gitea/gitea admin user create --config "$config" --admin \
            --username server-admin --email admin@droidve.invalid \
            --password="$(cat .initial)" --must-change-password=false
    fi
    rm .initial
fi
exec /opt/gitea/gitea web --config /var/lib/gitea/custom/conf/app.ini
