/* Guest helper for the alternate-stack and cmdline regression. */
#define _GNU_SOURCE
#include <fcntl.h>
#include <signal.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/prctl.h>
#include <unistd.h>

#ifndef PR_GET_AUXV
#define PR_GET_AUXV 0x41555856
#endif

int main(int argc, char** argv) {
    stack_t ss;
    memset(&ss, 0, sizeof(ss));
    ss.ss_size = (size_t)sysconf(_SC_MINSIGSTKSZ);
    if (ss.ss_size < 4096) ss.ss_size = 4096;
    ss.ss_sp = malloc(ss.ss_size);
    if (!ss.ss_sp) return 2;
    if (sigaltstack(&ss, NULL) != 0) {
        perror("sigaltstack");
        return 3;
    }

    /* openat is trapped, so the SIGSYS handler runs on the alternate stack. */
    int fd = open("/proc/self/cmdline", O_RDONLY);
    if (fd < 0) {
        perror("cmdline");
        return 4;
    }
    char buf[512];
    ssize_t n = read(fd, buf, sizeof(buf) - 1);
    close(fd);
    if (n <= 0) return 5;
    buf[n] = '\0';

    const char* expect = argc > 1 ? argv[1] : argv[0];
    if (strcmp(buf, expect) != 0) {
        fprintf(stderr, "cmdline %s != %s\n", buf, expect);
        return 6;
    }
    if (strstr(buf, "droidve-runtime") != NULL) return 7;

    fd = open("/proc/self/auxv", O_RDONLY);
    if (fd < 0) return 8;
    uint64_t pair[2];
    const char* execfn = NULL;
    while (read(fd, pair, sizeof(pair)) == (ssize_t)sizeof(pair)) {
        if (pair[0] == 31) execfn = (const char*)(uintptr_t)pair[1];
        if (pair[0] == 0) break;
    }
    close(fd);
    if (!execfn || strcmp(execfn, argv[0]) != 0) {
        fprintf(stderr, "auxv AT_EXECFN %s\n", execfn ? execfn : "(missing)");
        return 9;
    }
    if (strstr(execfn, "droidve-runtime") != NULL) return 10;

    uint64_t auxv[64];
    long auxv_len = prctl(PR_GET_AUXV, auxv, sizeof(auxv), 0, 0);
    if (auxv_len > 0) {
        const char* prctl_execfn = NULL;
        for (size_t i = 0; i + 1 < 64 && auxv[i] != 0; i += 2) {
            if (auxv[i] == 31) prctl_execfn = (const char*)(uintptr_t)auxv[i + 1];
        }
        if (!prctl_execfn || strcmp(prctl_execfn, argv[0]) != 0) {
            fprintf(stderr, "PR_GET_AUXV AT_EXECFN %s\n", prctl_execfn ? prctl_execfn : "(missing)");
            return 15;
        }
    }

    fd = open("/proc/self/maps", O_RDONLY);
    if (fd < 0) return 11;
    char maps[8192];
    n = read(fd, maps, sizeof(maps) - 1);
    close(fd);
    if (n <= 0) return 12;
    maps[n] = '\0';
    if (strstr(maps, "droidve-runtime") != NULL) {
        fprintf(stderr, "maps still names the runtime\n");
        return 13;
    }
    if (strstr(maps, argv[0]) == NULL) {
        fprintf(stderr, "maps missing guest executable\n");
        return 14;
    }
    return 0;
}
