#!/bin/bash
set -eu
# The guest decides which installed binaries are available. No host-supplied arguments.
systemd-run --unit=dve-launcher --collect --setenv=DISPLAY=:0 --setenv=HOME=/root /bin/bash -c '
    until [[ -S /tmp/.X11-unix/X0 ]]; do sleep 1; done
    cd /host || exit 1
    serve() {
        local app=$1
        shift
        while touch "ready-$app"; do
            until [[ -d launch-$app ]] && rmdir "launch-$app"; do sleep 1; done
            rm -f "ready-$app"
            (cd "$HOME" && "$@")
        done
    }
    if [[ -x /usr/local/bin/dve-wine ]]; then
        serve notepad /usr/local/bin/dve-wine notepad.exe &
    fi
    if [[ -x /usr/bin/dillo ]]; then
        serve dillo /usr/bin/dillo &
    fi
    for term in xterm xfce4-terminal qterminal lxterminal konsole foot kitty alacritty bterm; do
        if [[ -x /usr/bin/$term ]]; then
            serve terminal "/usr/bin/$term" &
            break
        fi
    done
    wait
'
