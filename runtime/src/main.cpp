// Modified for DroidVE on 2026-12-30. See NOTICE for upstream attribution.
#include <errno.h>
#include <fcntl.h>
#include <limits.h>
#include <signal.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/auxv.h>
#include <sys/mman.h>
#include <sys/syscall.h>
#include <unistd.h>

#if defined(__GLIBC__) && defined(__NR_rseq)
#include <sys/rseq.h>
#if defined(__x86_64__)
#include <asm/prctl.h>
#endif
#endif

#include "arch.hpp"
#include "elf_loader.hpp"
#include "path.hpp"
#include "rt_util.hpp"
#include "seccomp.hpp"
#include "state.hpp"
#include "sysvshm.hpp"

namespace plx {
PlxState g_state{};
}  // namespace plx

namespace {

void usage() {
    fprintf(stderr,
            "Usage: droidve-runtime [options] -- <program> [args...]\n"
            "  --root <dir>       Path to guest Linux rootfs\n"
            "  --instance-id <id> Instance namespace (default: process ID)\n"
            "  --cwd <dir>        Initial guest directory (default: /)\n"
            "  --hostname <name>  Override guest uname nodename\n"
            "  --phone <dir>      Host directory mounted as /mnt/phone\n"
            "  --fakeroot <0|1>   Enable fakeroot metadata (default: 1)\n"
            "  --log <file>       Log file path\n"
            "  -v                 Verbose logging\n"
            "  --probe            Print runtime capabilities and exit\n");
}

void strip_trailing_slash(char* path) {
    size_t l = strlen(path);
    while (l > 1 && path[l - 1] == '/') path[--l] = '\0';
}

void unregister_host_rseq() {
#if defined(__GLIBC__) && defined(__NR_rseq)
    if (__rseq_size == 0) return;
    unsigned long tp = 0;
#if defined(__x86_64__)
    if (plx::raw_syscall2(__NR_arch_prctl, ARCH_GET_FS, reinterpret_cast<long>(&tp)) != 0 || tp == 0) return;
#elif defined(__aarch64__)
    asm volatile("mrs %0, tpidr_el0" : "=r"(tp));
    if (tp == 0) return;
#else
    return;
#endif
    auto rseq_addr = static_cast<long>(static_cast<uintptr_t>(tp) + __rseq_offset);
    // Kernel requires the exact registered length (>= 32 bytes / ORIG_RSEQ_SIZE),
    // whereas glibc sets __rseq_size to active feature size (20) on older ABI.
    uint32_t rseq_len = __rseq_size < 32u ? 32u : __rseq_size;
    long rc = plx::raw_syscall4(__NR_rseq, rseq_addr, rseq_len, RSEQ_FLAG_UNREGISTER, RSEQ_SIG);
    if (rc != 0 && rseq_len != 32u) {
        plx::raw_syscall4(__NR_rseq, rseq_addr, 32u, RSEQ_FLAG_UNREGISTER, RSEQ_SIG);
    }
#endif
}

}  // namespace

int main(int argc, char** argv) {
    plx::g_state.fakeroot = true;
    plx::g_state.log_fd = -1;
    plx::g_state.page_size = getauxval(AT_PAGESZ);
    if (!plx::g_state.page_size) plx::g_state.page_size = 4096;
    plx::g_state.hwcap = getauxval(AT_HWCAP);
    plx::g_state.hwcap2 = getauxval(AT_HWCAP2);
    plx::g_state.vdso_addr = getauxval(AT_SYSINFO_EHDR);
    plx::g_state.clktck = getauxval(AT_CLKTCK);
    if (!plx::g_state.clktck) plx::g_state.clktck = 100;
    char default_id[24];
    snprintf(default_id, sizeof(default_id), "%d", getpid());
    const char* id = default_id;
    const char* cwd = "/";
    const char* hostname = nullptr;
    plx::rt_str_copy(plx::g_state.cwd_vpath, sizeof(plx::g_state.cwd_vpath), "/");

    const char* root_arg = nullptr;
    const char* phone_arg = nullptr;
    const char* log_arg = nullptr;
    bool probe = false;
    int prog_idx = -1;

    for (int i = 1; i < argc; ++i) {
        if (strcmp(argv[i], "--") == 0) {
            prog_idx = i + 1;
            break;
        } else if (strcmp(argv[i], "--root") == 0 && i + 1 < argc) {
            root_arg = argv[++i];
        } else if (strcmp(argv[i], "--instance-id") == 0 && i + 1 < argc) {
            id = argv[++i];
        } else if (strcmp(argv[i], "--cwd") == 0 && i + 1 < argc) {
            cwd = argv[++i];
        } else if (strcmp(argv[i], "--hostname") == 0 && i + 1 < argc) {
            hostname = argv[++i];
        } else if (strcmp(argv[i], "--phone") == 0 && i + 1 < argc) {
            phone_arg = argv[++i];
        } else if (strcmp(argv[i], "--fakeroot") == 0 && i + 1 < argc) {
            plx::g_state.fakeroot = (atoi(argv[++i]) != 0);
        } else if (strcmp(argv[i], "--log") == 0 && i + 1 < argc) {
            log_arg = argv[++i];
        } else if (strcmp(argv[i], "-v") == 0) {
            plx::g_state.verbose = true;
        } else if (strcmp(argv[i], "--probe") == 0) {
            probe = true;
        } else if (strcmp(argv[i], "--help") == 0 || strcmp(argv[i], "-h") == 0) {
            usage();
            return 0;
        } else if (argv[i][0] == '-') {
            usage();
            return 2;
        } else {
            prog_idx = i;
            break;
        }
    }

    if (probe) {
        plx::capture_host_ranges();
        printf("arch=%s page_size=%lu host_ranges=%zu runtime_ranges=%zu seccomp=ready\n",
               plx::kArchName,
               static_cast<unsigned long>(plx::g_state.page_size),
               plx::g_state.host_range_count,
               plx::g_state.runtime_range_count);
        return 0;
    }

    if (!root_arg || prog_idx < 0 || prog_idx >= argc) {
        usage();
        return 2;
    }

    constexpr char id_chars[] = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789._-";
    if (!*id || id[strspn(id, id_chars)] ||
        !plx::rt_str_copy(plx::g_state.instance_id, sizeof(plx::g_state.instance_id), id)) {
        fprintf(stderr, "Expected --instance-id of 1-64 characters from A-Z, a-z, 0-9, '.', '_' or '-'.\n");
        return 2;
    }
    if (hostname && (!*hostname ||
        !plx::rt_str_copy(plx::g_state.hostname, sizeof(plx::g_state.hostname), hostname))) {
        fprintf(stderr, "Expected --hostname of 1-64 bytes.\n");
        return 2;
    }

    // The guest replaces this process in place. Group signals reach it and
    // its children directly. A PTY session leader already owns its group.
    if (getpgrp() != getpid() && setpgid(0, 0) < 0) {
        perror("setpgid");
        return 1;
    }
    sigset_t unblock;
    sigemptyset(&unblock);
    sigaddset(&unblock, SIGTERM);
    sigaddset(&unblock, SIGSYS);
    if (signal(SIGTERM, SIG_DFL) == SIG_ERR || sigprocmask(SIG_UNBLOCK, &unblock, nullptr)) {
        perror("signal setup");
        return 1;
    }

    char resolved_root[PATH_MAX];
    if (!realpath(root_arg, resolved_root)) {
        fprintf(stderr, "[plx] invalid --root '%s': %s\n", root_arg, strerror(errno));
        return 1;
    }
    strip_trailing_slash(resolved_root);
    plx::rt_str_copy(plx::g_state.rootfs, sizeof(plx::g_state.rootfs), resolved_root);
    plx::g_state.rootfs_len = strlen(plx::g_state.rootfs);

    if (phone_arg) {
        char resolved_phone[PATH_MAX];
        if (realpath(phone_arg, resolved_phone)) {
            strip_trailing_slash(resolved_phone);
            plx::rt_str_copy(plx::g_state.phone_dir, sizeof(plx::g_state.phone_dir), resolved_phone);
            plx::g_state.phone_dir_len = strlen(plx::g_state.phone_dir);
        }
    }

    if (log_arg) {
        plx::g_state.log_fd = open(log_arg, O_WRONLY | O_CREAT | O_APPEND | O_CLOEXEC, 0600);
    }

    if (!plx::sysvshm_init()) {
        fprintf(stderr, "Cannot initialize SysV shared memory for this rootfs.\n");
        return 1;
    }
    char host_cwd[PATH_MAX];
    int err = plx::resolve_path(AT_FDCWD, cwd, host_cwd, sizeof(host_cwd), true,
                                nullptr, plx::g_state.cwd_vpath, sizeof(plx::g_state.cwd_vpath));
    if (err < 0 || chdir(host_cwd)) {
        fprintf(stderr, "Invalid --cwd '%s': %s\n", cwd, strerror(err < 0 ? -err : errno));
        return 1;
    }

    // Allocate dedicated 256 KB altstack for SIGSYS (prevents self-munmap during execve).
    void* alt = mmap(nullptr, plx::kAltStackSize, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
    if (alt == MAP_FAILED) {
        fprintf(stderr, "[plx] altstack mmap failed: %s\n", strerror(errno));
        return 1;
    }
    stack_t ss{};
    ss.ss_sp = alt;
    ss.ss_size = plx::kAltStackSize;
    ss.ss_flags = 0;
    if (sigaltstack(&ss, nullptr) != 0) {
        fprintf(stderr, "[plx] sigaltstack failed: %s\n", strerror(errno));
        return 1;
    }
    plx::g_state.altstack_base = reinterpret_cast<uint64_t>(alt);
    plx::g_state.altstack_size = plx::kAltStackSize;

    // Capture our runtime/text ranges BEFORE loading the guest ELF.
    plx::capture_host_ranges();

    // Load initial guest ELF/script while still in host context (uc == nullptr).
    const char* guest_prog = argv[prog_idx];
    const char* const* guest_argv = &argv[prog_idx];
    if (setenv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", 0) ||
        setenv("HOME", "/root", 0) || setenv("TERM", "xterm-256color", 0) ||
        setenv("LANG", "C.UTF-8", 0) ||
        setenv("DROIDVE_INSTANCE_ID", id, 1) || setenv("PWD", plx::g_state.cwd_vpath, 1) ||
        setenv("TMPDIR", "/tmp", 1) || (hostname && setenv("HOSTNAME", hostname, 1))) {
        perror("guest environment");
        return 1;
    }

    plx::GuestEntry entry{};
    int rc = plx::load_and_exec(AT_FDCWD, guest_prog, guest_argv, environ, 0, nullptr, &entry);
    if (rc < 0) {
        fprintf(stderr, "[plx] failed to load '%s': %s\n", guest_prog, strerror(-rc));
        return 126;
    }

    // Install SIGSYS handler & selective seccomp-BPF filter, then jump into ld-linux!
    plx::install_seccomp_and_signals();
    unregister_host_rseq();
    plx::plx_jump_to_guest(entry.sp, entry.pc);
}
