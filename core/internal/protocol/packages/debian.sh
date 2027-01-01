# The Debian base includes the archive keyring. Use APT's signed package
# indexes, without invoking maintainer scripts or starting system daemons.
if [ ! -f /opt/droidve-installed ]; then
    echo "Preparing Debian dependencies. First start needs network access."
    echo 'deb [signed-by=/usr/share/keyrings/debian-archive-keyring.pgp] http://deb.debian.org/debian trixie main' >/opt/droidve.list
    fetch() {
        # Reuse APT's partial files across short Android network outages.
        attempt=0
        while :; do
            if LC_ALL=C apt-get -o Dir::Etc::sourcelist=/opt/droidve.list -o Dir::Etc::sourceparts=- -o Acquire::Retries=2 -o APT::Update::Error-Mode=any -o Acquire::Languages=none -o APT::Sandbox::User=root "$@" 2>/opt/droidve-apt.err; then
                cat /opt/droidve-apt.err >&2
                break
            else
                result=$?
            fi
            if [ "$attempt" -ge 2 ] || ! grep -Eq 'Temporary failure resolving|Connection timed out|Network is unreachable|Connection reset by peer' /opt/droidve-apt.err ||
                grep -Eiq 'signature|not signed|hash sum mismatch|unauthenticated|NO_PUBKEY|not valid yet|expired' /opt/droidve-apt.err; then
                cat /opt/droidve-apt.err >&2
                return "$result"
            fi
            attempt=$((attempt + 1))
            sleep $((attempt * 15))
        done
        rm -f /opt/droidve-apt.err
    }
    fetch update
    fetch --no-install-recommends --download-only -y install "$@"
    for package in /var/cache/apt/archives/*.deb; do
        case "$package" in
            */perl_*)
                # Android denies hard links. Skip the redundant perlbug alias.
                dpkg-deb --fsys-tarfile "$package" > /opt/perl.tar
                tar -C / -xf /opt/perl.tar --exclude=./usr/bin/perlthanks
                rm /opt/perl.tar ;;
            *) dpkg-deb -x "$package" / ;;
        esac
        basename "$package" >> /opt/droidve-packages
    done
    rm -f /var/cache/apt/archives/*.deb
    touch /opt/droidve-installed
fi
