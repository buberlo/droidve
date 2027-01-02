// Modified for DroidVE on 2026-12-30. See NOTICE for upstream attribution.
#include "seccomp.hpp"

#include <errno.h>
#include <linux/filter.h>
#include <linux/sched.h>
#include <linux/seccomp.h>
#include <signal.h>
#include <stddef.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <sys/prctl.h>
#include <sys/syscall.h>
#include <unistd.h>

#include "arch.hpp"
#include "state.hpp"

extern "C" void plx_on_sigsys(int sig, siginfo_t* si, void* ucv);

namespace plx {

namespace {

constexpr size_t kMaxBpf = 512;

struct BpfBuf {
    sock_filter data[kMaxBpf];
    size_t count = 0;

    void push(const sock_filter& f) {
        if (count >= kMaxBpf) {
            fprintf(stderr, "[plx] seccomp BPF overflow\n");
            _exit(127);
        }
        data[count++] = f;
    }
};

void emit_ip_allow(BpfBuf& prog, const AddrRange& r) {
    // Split ranges so each lies inside one 4 GiB window (BPF loads 32 bits at a time).
    uint64_t a = r.start;
    uint64_t b = r.end;
    constexpr uint32_t kIpLo = static_cast<uint32_t>(offsetof(seccomp_data, instruction_pointer));
    constexpr uint32_t kIpHi = kIpLo + 4;
    while (a < b) {
        uint64_t win_end = (a | 0xFFFFFFFFull) + 1;
        uint64_t e = (win_end == 0 || b < win_end) ? b : win_end;
        uint32_t hi = static_cast<uint32_t>(a >> 32);
        uint32_t lo = static_cast<uint32_t>(a);
        uint32_t last = static_cast<uint32_t>(e - 1);
        prog.push(BPF_JUMP(BPF_JMP | BPF_JEQ | BPF_K, hi, 0, 5));
        prog.push(BPF_STMT(BPF_LD | BPF_W | BPF_ABS, kIpLo));
        prog.push(BPF_JUMP(BPF_JMP | BPF_JGE | BPF_K, lo, 0, 2));
        prog.push(BPF_JUMP(BPF_JMP | BPF_JGT | BPF_K, last, 1, 0));
        prog.push(BPF_STMT(BPF_RET | BPF_K, SECCOMP_RET_ALLOW));
        prog.push(BPF_STMT(BPF_LD | BPF_W | BPF_ABS, kIpHi));
        a = e;
        if (a == 0) break;
    }
}

void emit_trap_nr(BpfBuf& prog, uint32_t nr) {
    prog.push(BPF_JUMP(BPF_JMP | BPF_JEQ | BPF_K, nr, 0, 1));
    prog.push(BPF_STMT(BPF_RET | BPF_K, SECCOMP_RET_TRAP | kGuestTrap));
}

}  // namespace

void install_seccomp_and_signals(bool use_guest_altstack) {
    // 1. Register SIGSYS using libc sigaction() BEFORE entering guest so SA_RESTORER
    //    is populated cleanly inside our static runtime binary.
    struct sigaction sa{};
    sa.sa_flags = SA_SIGINFO | SA_NODEFER | (use_guest_altstack ? SA_ONSTACK : 0);
    sigemptyset(&sa.sa_mask);
    // Defer Go async-preemption (SIGURG) while emulating a syscall on the altstack.
    sigaddset(&sa.sa_mask, SIGURG);
    sa.sa_sigaction = plx_on_sigsys;
    if (sigaction(SIGSYS, &sa, nullptr) != 0) {
        fprintf(stderr, "[plx] sigaction(SIGSYS) failed: %s\n", strerror(errno));
        _exit(127);
    }

    // 2. Build selective BPF filter (Default ALLOW for hot-path syscalls).
    BpfBuf prog;
    prog.push(BPF_STMT(BPF_LD | BPF_W | BPF_ABS, static_cast<uint32_t>(offsetof(seccomp_data, arch))));
    prog.push(BPF_JUMP(BPF_JMP | BPF_JEQ | BPF_K, kAuditArch, 1, 0));
    prog.push(BPF_STMT(BPF_RET | BPF_K, SECCOMP_RET_KILL_PROCESS));

    prog.push(BPF_STMT(BPF_LD | BPF_W | BPF_ABS, static_cast<uint32_t>(offsetof(seccomp_data, instruction_pointer) + 4)));
    for (size_t i = 0; i < g_state.host_range_count; ++i) {
        emit_ip_allow(prog, g_state.host_ranges[i]);
    }

    prog.push(BPF_STMT(BPF_LD | BPF_W | BPF_ABS, static_cast<uint32_t>(offsetof(seccomp_data, nr))));

    // mprotect(addr, len, prot): trap only when PROT_EXEC is set.
    prog.push(BPF_JUMP(BPF_JMP | BPF_JEQ | BPF_K, __NR_mprotect, 0, 4));
    prog.push(BPF_STMT(BPF_LD | BPF_W | BPF_ABS, static_cast<uint32_t>(offsetof(seccomp_data, args[2]))));
    prog.push(BPF_JUMP(BPF_JMP | BPF_JSET | BPF_K, PROT_EXEC, 0, 1));
    prog.push(BPF_STMT(BPF_RET | BPF_K, SECCOMP_RET_TRAP | kGuestTrap));
    prog.push(BPF_STMT(BPF_RET | BPF_K, SECCOMP_RET_ALLOW));

    // clone(flags, stack, ...): trap only non-thread calls with CLONE_VM or CLONE_VFORK
    // (vfork / posix_spawn); allow pthread_create (CLONE_THREAD) and plain fork natively.
    prog.push(BPF_JUMP(BPF_JMP | BPF_JEQ | BPF_K, __NR_clone, 0, 5));
    prog.push(BPF_STMT(BPF_LD | BPF_W | BPF_ABS, static_cast<uint32_t>(offsetof(seccomp_data, args[0]))));
    prog.push(BPF_JUMP(BPF_JMP | BPF_JSET | BPF_K, CLONE_THREAD, 2, 0));
    prog.push(BPF_JUMP(BPF_JMP | BPF_JSET | BPF_K, CLONE_VM | CLONE_VFORK, 0, 1));
    prog.push(BPF_STMT(BPF_RET | BPF_K, SECCOMP_RET_TRAP | kGuestTrap));
    prog.push(BPF_STMT(BPF_RET | BPF_K, SECCOMP_RET_ALLOW));

    const uint32_t kTrapped[] = {
        __NR_openat,
#ifdef __NR_openat2
        __NR_openat2,
#endif
        __NR_newfstatat,
#ifdef __NR_statx
        __NR_statx,
#endif
        __NR_faccessat,
#ifdef __NR_faccessat2
        __NR_faccessat2,
#endif
        __NR_readlinkat,
        __NR_mkdirat,
        __NR_unlinkat,
        __NR_renameat,
#ifdef __NR_renameat2
        __NR_renameat2,
#endif
        __NR_linkat,
        __NR_symlinkat,
        __NR_mknodat,
        __NR_fchmodat,
#ifdef __NR_fchmodat2
        __NR_fchmodat2,
#endif
        __NR_fchownat,
        __NR_utimensat,
        __NR_statfs,
        __NR_truncate,
        __NR_chdir,
        __NR_getcwd,
        __NR_chroot,
        __NR_mount,
        __NR_umount2,
        __NR_uname,
#if defined(__ANDROID__) && defined(__NR_accept) && defined(__NR_accept4)
        __NR_accept,
#endif
        __NR_bind,
        __NR_connect,

        // Legacy non-*at syscalls (x86_64 glibc)
#ifdef __NR_open
        __NR_open,
#endif
#ifdef __NR_creat
        __NR_creat,
#endif
#ifdef __NR_stat
        __NR_stat,
#endif
#ifdef __NR_lstat
        __NR_lstat,
#endif
#ifdef __NR_access
        __NR_access,
#endif
#ifdef __NR_readlink
        __NR_readlink,
#endif
#ifdef __NR_mkdir
        __NR_mkdir,
#endif
#ifdef __NR_rmdir
        __NR_rmdir,
#endif
#ifdef __NR_unlink
        __NR_unlink,
#endif
#ifdef __NR_rename
        __NR_rename,
#endif
#ifdef __NR_link
        __NR_link,
#endif
#ifdef __NR_symlink
        __NR_symlink,
#endif
#ifdef __NR_mknod
        __NR_mknod,
#endif
#ifdef __NR_chmod
        __NR_chmod,
#endif
#ifdef __NR_chown
        __NR_chown,
#endif
#ifdef __NR_lchown
        __NR_lchown,
#endif

        __NR_execve,
#ifdef __NR_execveat
        __NR_execveat,
#endif

        __NR_fstat,
        __NR_fchmod,
        __NR_fchown,
        __NR_getuid,
        __NR_geteuid,
        __NR_getresuid,
        __NR_getgid,
        __NR_getegid,
        __NR_getresgid,
        __NR_setuid,
        __NR_setgid,
        __NR_setreuid,
        __NR_setregid,
        __NR_setresuid,
        __NR_setresgid,
        __NR_setgroups,
        __NR_getgroups,
        __NR_capget,
        __NR_capset,

        __NR_rt_sigaction,
        __NR_rt_sigprocmask,
        __NR_rt_sigsuspend,
        __NR_sigaltstack,
#ifdef __NR_seccomp
        __NR_seccomp,
#endif
#ifdef __NR_rseq
        __NR_rseq,
#endif
#ifdef __NR_vfork
        __NR_vfork,
#endif
#ifdef __NR_clone3
        __NR_clone3,
#endif
#ifdef __NR_inotify_add_watch
        __NR_inotify_add_watch,
#endif
        __NR_prctl,

        __NR_shmget,
        __NR_shmat,
        __NR_shmdt,
        __NR_shmctl,
    };

    for (uint32_t nr : kTrapped) {
        emit_trap_nr(prog, nr);
    }

    prog.push(BPF_STMT(BPF_RET | BPF_K, SECCOMP_RET_ALLOW));

    sock_fprog fp{static_cast<unsigned short>(prog.count), prog.data};
    if (prctl(PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0) != 0) {
        fprintf(stderr, "[plx] PR_SET_NO_NEW_PRIVS failed: %s\n", strerror(errno));
        _exit(127);
    }
    if (syscall(SYS_seccomp, SECCOMP_SET_MODE_FILTER, 0, &fp) != 0) {
        fprintf(stderr, "[plx] seccomp filter rejected: %s\n", strerror(errno));
        _exit(127);
    }
}

}  // namespace plx
