// Mirror only the final stereo playback mix. Never wait for the remote browser
// or allocate memory in the AAudio callback.
#pragma once
#include <atomic>
#include <cstddef>
#include <cstdio>
#include <sys/socket.h>
#include <sys/un.h>
#include <unistd.h>
#include "../common/sound.hpp"

namespace dve {
static_assert(sound::kRate == 48000 && sizeof(sound::Frame) == 8);
inline std::atomic<int> output{-1};

// Called by the mixer's control loop, outside the real-time callback.
inline void connect_audio(uint64_t now) {
    static uint64_t retry = 0;
    if (output.load() >= 0 || now < retry) return;
    retry = now + 250000000ULL;
    int fd = socket(AF_UNIX, SOCK_STREAM | SOCK_NONBLOCK | SOCK_CLOEXEC, 0);
    if (fd < 0) return;
    sockaddr_un addr{};
    addr.sun_family = AF_UNIX;
    int n = snprintf(addr.sun_path + 1, sizeof(addr.sun_path) - 1, "dve-audio-%u-windows", getuid());
    ucred peer{};
    socklen_t len = sizeof(peer);
    if (connect(fd, reinterpret_cast<sockaddr*>(&addr), offsetof(sockaddr_un, sun_path) + n + 1) ||
        getsockopt(fd, SOL_SOCKET, SO_PEERCRED, &peer, &len) || len != sizeof(peer) || peer.uid != getuid()) {
        close(fd);
        return;
    }
    output.store(fd);
}

// A single producer calls mix(). A partial write closes the stream so an
// incomplete float or stereo pair can never shift subsequent samples.
inline void playback(const sound::Frame* data, uint32_t count) {
    int fd = output.load();
    if (fd < 0) return;
    size_t bytes = count * sizeof(*data);
    ssize_t sent = send(fd, data, bytes, MSG_NOSIGNAL | MSG_DONTWAIT);
    if (sent == static_cast<ssize_t>(bytes) || (sent < 0 && errno == EAGAIN)) return;
    if (output.compare_exchange_strong(fd, -1)) close(fd);
}
}
