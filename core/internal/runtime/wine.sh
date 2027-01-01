#!/bin/bash
set -euo pipefail
# Runs inside the disposable ARM64 guest via the distribution's first-boot service.
if [[ ! -e /opt/droidve-wine/ready ]]; then
    cd /host
    sha256sum -c packages.sha256
    mkdir -p /opt/droidve-wine
    for package in wine64 libwine fonts-wine; do
        bsdtar -xOf "$package.deb" data.tar.xz | bsdtar --no-same-owner -xf - -C /opt/droidve-wine
    done
    cd /opt/droidve-wine/usr
    ln -sf wineserver64 lib/wine/wineserver
    for item in share/wine lib/wine lib/aarch64-linux-gnu; do
        if [[ ! -e /usr/$item ]]; then ln -s "$PWD/$item" "/usr/$item"; fi
    done
    cat >/usr/local/bin/dve-wine <<'RUN'
#!/bin/sh
export WINEDLLPATH=/opt/droidve-wine/usr/lib/aarch64-linux-gnu/wine
export WINESERVER=/opt/droidve-wine/usr/lib/wine/wineserver64
export WINELOADER=/opt/droidve-wine/usr/lib/wine/wine64
exec "$WINELOADER" "$@"
RUN
    chmod 755 /usr/local/bin/dve-wine
    cat >/usr/share/applications/dve-notepad.desktop <<'ENTRY'
[Desktop Entry]
Type=Application
Name=Windows Notepad (Wine)
Exec=/usr/local/bin/dve-wine notepad.exe
Icon=accessories-text-editor
Categories=Utility;TextEditor;
ENTRY
    /usr/local/bin/dve-wine --version
    touch /opt/droidve-wine/ready
fi
