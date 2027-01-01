# The Android app can bind loopback but cannot subscribe to network changes.
export JELLYFIN_DetectNetworkChange=false
export JELLYFIN_DATA_DIR="$HOME" JELLYFIN_CACHE_DIR="$HOME/cache" JELLYFIN_CONFIG_DIR="$HOME/config" JELLYFIN_WEB_DIR=/jellyfin/jellyfin-web JELLYFIN_FFMPEG=/usr/lib/jellyfin-ffmpeg/ffmpeg
mkdir -p "$JELLYFIN_CONFIG_DIR"
if [ ! -s "$JELLYFIN_CONFIG_DIR/network.xml" ]; then
printf '<NetworkConfiguration><InternalHttpPort>%s</InternalHttpPort><EnableUPnP>false</EnableUPnP><EnableRemoteAccess>false</EnableRemoteAccess><LocalNetworkAddresses><string>127.0.0.1</string></LocalNetworkAddresses></NetworkConfiguration>' "$DVE_HTTP_PORT" >"$JELLYFIN_CONFIG_DIR/network.xml"
fi
exec /jellyfin/jellyfin
