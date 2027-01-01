cd /usr/src/app
export PATH="$PATH:/usr/src/app/server/bin" NODE_ENV=production
export IMMICH_HOST=127.0.0.1 IMMICH_PORT="$DVE_HTTP_PORT" IMMICH_MEDIA_LOCATION="$HOME/library"
export DB_HOSTNAME=127.0.0.1 DB_PORT="$DVE_PG_PORT" DB_USERNAME=postgres DB_DATABASE_NAME=immich DB_VECTOR_EXTENSION=pgvector
export REDIS_HOSTNAME=127.0.0.1 REDIS_PORT="$DVE_REDIS_PORT" IMMICH_MACHINE_LEARNING_ENABLED=false
export MAGICK_CONFIGURE_PATH=/etc/ImageMagick XDG_DATA_DIRS=/usr/lib/jellyfin-ffmpeg/share:/usr/local/share:/usr/share
DB_PASSWORD=$(cat "$HOME/.initial")
REDIS_PASSWORD=$(cat "$HOME/.redis-password")
export DB_PASSWORD REDIS_PASSWORD
mkdir -p "$IMMICH_MEDIA_LOCATION"
exec bash /usr/src/app/server/bin/start.sh
