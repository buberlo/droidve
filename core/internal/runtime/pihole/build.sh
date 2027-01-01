set -eu
cd "$HOME/build188"
exec >build.log 2>&1
echo "Platform $(uname -m) Alpine $(cat /etc/alpine-release)"
apk verify packages/*.apk
echo "Verified $(ls packages/*.apk | wc -l) packages"
mkdir -p toolchain2
for f in packages/*.apk; do case "$f" in packages/binutils-*|packages/gcc-*) continue;; esac; apk extract --no-chown --destination toolchain2 "$f"; done
tar -xzf binutils.tgz -C toolchain2
tar -xzf gcc.tgz -C toolchain2
echo '7698705feac1eb69f25ed69f374cfe5e84428bd13bfd0c2e8da262c87835d3bd  source.tar.gz' | sha256sum -c -
tar -xzf source.tar.gz
toolchain="$PWD/toolchain2"
export PATH="$toolchain/usr/bin:$toolchain/bin:$PATH"
export LD_LIBRARY_PATH="$toolchain/usr/lib:$toolchain/lib"
export C_INCLUDE_PATH="$toolchain/usr/include"
export LIBRARY_PATH="$toolchain/usr/lib:$toolchain/lib:/usr/lib:/lib"
export CMAKE_PREFIX_PATH="$toolchain/usr"
export GIT_BRANCH=droidve-loopback GIT_HASH="$(sha256sum loopback.patch | cut -c1-8)" GIT_VERSION=v6.9.1-droidve GIT_TAG=v6.9.1-droidve GIT_DATE='2027-01-01'
gcc --version
cmake --version
xxd -v
cd FTL-6.9.1
patch -p1 < ../loopback.patch
export STATIC=true
cmake -S . -B ../build -DCMAKE_BUILD_TYPE=Release -DUSE_DBUS=OFF -DUSE_READLINE=OFF -DUSE_CONNTRACK=OFF -DUSE_NFTSET=OFF -DUSE_MBED_TLS=OFF
cmake --build ../build --parallel 2
cd ../build
find . -type f -name pihole-FTL -print
./pihole-FTL verify
./pihole-FTL -v
echo BUILD_COMPLETE
