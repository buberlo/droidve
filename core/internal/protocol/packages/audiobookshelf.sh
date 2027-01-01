cd /app
export LD_LIBRARY_PATH=/opt/books-node/usr/lib
export ICU_DATA=/opt/books-node/usr/share/icu/78.1 NODE_ICU_DATA=/opt/books-node/usr/share/icu/78.1
export PATH="/opt/books-node/usr/bin:$PATH"
export SOURCE=docker FFMPEG_PATH=/usr/bin/ffmpeg FFPROBE_PATH=/usr/bin/ffprobe
export REACT_CLIENT_PATH=/app/client-react NUSQLITE3_DIR=/usr/local/lib/nusqlite3
export NUSQLITE3_PATH="$NUSQLITE3_DIR/libnusqlite3.so"
export PORT="$DVE_HTTP_PORT" HOST=127.0.0.1 CONFIG_PATH="$HOME/config" METADATA_PATH="$HOME/metadata" NODE_ENV=production
exec node dist-server/index.js
