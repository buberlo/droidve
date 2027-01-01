// Feed a known, silent-on-device stereo test stream to the packaged mixer.
#include "sound.hpp"
#include <bit>
#include <fcntl.h>
#include <sys/mman.h>
#include <unistd.h>
#include <cstdlib>
#include <cstdio>

int main(int argc, char** argv) {
    if (argc != 2) return 1;
    int fd = open("test-ring", O_CREAT | O_EXCL | O_RDWR, 0600);
    if (fd < 0) return 2;
    unlink("test-ring");
    if (ftruncate(fd, sound::kSize)) return 3;
    auto* sh = static_cast<sound::Shared*>(mmap(nullptr, sound::kSize,
        PROT_READ | PROT_WRITE, MAP_SHARED, fd, 0));
    if (sh == MAP_FAILED) return 4;
    auto& s = sh->streams[0];
    s.pid = getpid();
    sh->gain = s.gain[0] = s.gain[1] = std::bit_cast<uint32_t>(1.0f);
    for (unsigned i = 0; i < sound::kRingFrames; ++i)
        sound::ring(sh, 0)[i] = {0.25f, -0.5f};
    s.written = sound::kRingFrames;
    s.running = 1;
    if (dup2(fd, 3) < 0) return 5;
    setenv("POCKETNT_SOUND", "/dev/null", 1);
    execl(argv[1], argv[1], nullptr);
    perror("mixer");
    return 6;
}
