// Modified for DroidVE on 2026-12-30. See NOTICE for upstream attribution.
#include "seccomp.hpp"
#include <errno.h>
#include <fcntl.h>
#include <linux/openat2.h>
#include <linux/sched.h>
#include <signal.h>
#include <sys/mman.h>
#include <sys/prctl.h>
#include <sys/socket.h>
#include <sys/stat.h>
#include <sys/un.h>
#include <sys/utsname.h>

#include "arch.hpp"
#include "elf_loader.hpp"
#include "fakeroot.hpp"
#include "path.hpp"
#include "rt_util.hpp"
#include "state.hpp"
#include "sysvshm.hpp"

namespace plx {

namespace {

constexpr uint64_t kSigBitSys = 1ull << (SIGSYS - 1);

long handle_openat(int dirfd, const char* path, int flags, uint32_t mode) {
    char host[kMaxPath];
    bool follow = (flags & O_NOFOLLOW) == 0;
    int rc = resolve_path(dirfd, path, host, sizeof(host), follow);
    if (rc < 0) return rc;
    bool creat = (flags & O_CREAT) != 0;
    uint32_t host_mode = (g_state.fakeroot && creat) ? (mode | 0600u) : mode;
    long r = raw_syscall4(__NR_openat, AT_FDCWD, reinterpret_cast<long>(host), flags, host_mode);
    if (r >= 0 && g_state.fakeroot && creat && is_inside_rootfs(host) &&
        ((mode & 0600u) != 0600u || (mode & 07000u) != 0u)) {
        sys_fakeroot_fchmod(static_cast<int>(r), mode);
    }
    return r;
}

long handle_newfstatat(int dirfd, const char* path, KernelStat* st, int flags) {
    if ((flags & AT_EMPTY_PATH) && (!path || path[0] == '\0')) {
        long r = raw_syscall4(__NR_newfstatat, dirfd, reinterpret_cast<long>(""),
                              reinterpret_cast<long>(st), flags);
        if (r == 0) fakeroot_patch_kstat(nullptr, dirfd, false, st);
        return r;
    }
    bool nofollow = (flags & AT_SYMLINK_NOFOLLOW) != 0;
    char host[kMaxPath];
    int rc = resolve_path(dirfd, path, host, sizeof(host), !nofollow);
    if (rc < 0) return rc;
    long r = raw_syscall4(__NR_newfstatat, AT_FDCWD, reinterpret_cast<long>(host),
                          reinterpret_cast<long>(st), flags);
    if (r == 0) fakeroot_patch_kstat(host, -1, nofollow, st);
    return r;
}

#ifdef __NR_statx
long handle_statx(int dirfd, const char* path, int flags, uint32_t mask, KernelStatx* stx) {
    if ((flags & AT_EMPTY_PATH) && (!path || path[0] == '\0')) {
        long r = raw_syscall5(__NR_statx, dirfd, reinterpret_cast<long>(""), flags, mask, reinterpret_cast<long>(stx));
        if (r == 0) fakeroot_patch_statx(nullptr, dirfd, false, stx);
        return r;
    }
    bool nofollow = (flags & AT_SYMLINK_NOFOLLOW) != 0;
    char host[kMaxPath];
    int rc = resolve_path(dirfd, path, host, sizeof(host), !nofollow);
    if (rc < 0) return rc;
    long r = raw_syscall5(__NR_statx, AT_FDCWD, reinterpret_cast<long>(host), flags, mask, reinterpret_cast<long>(stx));
    if (r == 0) fakeroot_patch_statx(host, -1, nofollow, stx);
    return r;
}
#endif

long handle_readlinkat(int dirfd, const char* path, char* buf, size_t bufsiz) {
    if (!path || !buf) return -EFAULT;
    if (bufsiz == 0) return -EINVAL;

    // Resolve up to final symlink without following it, capturing virtual path.
    char host[kMaxPath];
    char vpath[kMaxPath];
    int rc = resolve_path(dirfd, path, host, sizeof(host), false, nullptr, vpath, sizeof(vpath));
    if (rc < 0) return rc;

    // Check /proc/self/exe and /proc/<self_pid>/exe -> return virtual executable path!
    bool is_self_exe = (rt_strcmp(vpath, "/proc/self/exe") == 0);
    if (!is_self_exe && rt_strncmp(vpath, "/proc/", 6) == 0) {
        uint64_t pid = 0;
        const char* p = vpath + 6;
        int cur_pid = static_cast<int>(raw_syscall0(__NR_getpid));
        if (rt_dec_to_u64(p, pid) && static_cast<int>(pid) == cur_pid) {
            while (*p >= '0' && *p <= '9') ++p;
            if (rt_strcmp(p, "/exe") == 0) is_self_exe = true;
        }
    }
    if (is_self_exe && g_state.exe_vpath[0] == '/') {
        size_t l = rt_strlen(g_state.exe_vpath);
        if (l > bufsiz) l = bufsiz;
        rt_memcpy(buf, g_state.exe_vpath, l);
        return static_cast<long>(l);
    }

    long r = raw_syscall4(__NR_readlinkat, AT_FDCWD, reinterpret_cast<long>(host),
                        reinterpret_cast<long>(buf), static_cast<long>(bufsiz));
    if (r > 0 && rt_strncmp(vpath, "/proc/", 6) == 0) {
        char tmp[kMaxPath];
        size_t copy_n = static_cast<size_t>(r) < sizeof(tmp) - 1 ? static_cast<size_t>(r) : sizeof(tmp) - 1;
        rt_memcpy(tmp, buf, copy_n);
        tmp[copy_n] = '\0';
        char guest[kMaxPath];
        if (host_to_guest_path(tmp, guest, sizeof(guest)) == 0) {
            size_t gl = rt_strlen(guest);
            if (gl > bufsiz) gl = bufsiz;
            rt_memcpy(buf, guest, gl);
            return static_cast<long>(gl);
        }
    }
    return r;
}

long handle_chdir(const char* path) {
    char host[kMaxPath];
    char vpath[kMaxPath];
    int rc = resolve_path(AT_FDCWD, path, host, sizeof(host), true, nullptr, vpath, sizeof(vpath));
    if (rc < 0) return rc;
    long r = raw_syscall1(__NR_chdir, reinterpret_cast<long>(host));
    if (r == 0) rt_str_copy(g_state.cwd_vpath, sizeof(g_state.cwd_vpath), vpath);
    return r;
}

long handle_getcwd(char* buf, size_t size) {
    if (!buf || size == 0) return -EINVAL;
    char host[kMaxPath];
    long r = raw_syscall2(__NR_getcwd, reinterpret_cast<long>(host), sizeof(host));
    if (r < 0) return r;
    char guest[kMaxPath];
    if (host_to_guest_path(host, guest, sizeof(guest)) < 0) {
        rt_str_copy(guest, sizeof(guest), g_state.cwd_vpath[0] ? g_state.cwd_vpath : "/");
    }
    size_t need = rt_strlen(guest) + 1;
    if (need > size) return -ERANGE;
    rt_memcpy(buf, guest, need);
    return static_cast<long>(need);
}

long handle_unix_sockaddr(long nr, int sockfd, const struct sockaddr* addr, uint32_t addrlen) {
    if (!addr || addrlen < sizeof(sa_family_t) || addr->sa_family != AF_UNIX) {
        return raw_syscall3(nr, sockfd, reinterpret_cast<long>(addr), addrlen);
    }
    const auto* sun = reinterpret_cast<const struct sockaddr_un*>(addr);
    if (addrlen == sizeof(sa_family_t)) {  // Kernel autobind
        return raw_syscall3(nr, sockfd, reinterpret_cast<long>(addr), addrlen);
    }
    if (addrlen > sizeof(*sun)) return -EINVAL;
    if (!sun->sun_path[0]) {
        // Abstract names are byte strings, including any embedded NULs.
        sockaddr_un scoped{};
        scoped.sun_family = AF_UNIX;
        char* prefix = scoped.sun_path + 1;
        size_t cap = sizeof(scoped.sun_path) - 1;
        rt_str_copy(prefix, cap, "droidve:");
        rt_str_append(prefix, cap, g_state.instance_id);
        rt_str_append(prefix, cap, ":");
        size_t n = rt_strlen(prefix);
        if (addrlen + n > sizeof(scoped)) return -ENAMETOOLONG;
        rt_memcpy(prefix + n, sun->sun_path + 1, addrlen - sizeof(sa_family_t) - 1);
        return raw_syscall3(nr, sockfd, reinterpret_cast<long>(&scoped), addrlen + n);
    }
    char gpath[sizeof(sun->sun_path) + 1];
    size_t plen = addrlen - sizeof(sa_family_t);
    if (plen > sizeof(sun->sun_path)) plen = sizeof(sun->sun_path);
    rt_memcpy(gpath, sun->sun_path, plen);
    gpath[plen] = '\0';

    char host[kMaxPath];
    int rc = resolve_path(AT_FDCWD, gpath, host, sizeof(host), false);
    if (rc < 0) return rc;

    struct sockaddr_un nsun{};
    nsun.sun_family = AF_UNIX;
    size_t hlen = rt_strlen(host);
    if (hlen < sizeof(nsun.sun_path)) {
        rt_memcpy(nsun.sun_path, host, hlen + 1);
        return raw_syscall3(nr, sockfd, reinterpret_cast<long>(&nsun),
                            static_cast<long>(sizeof(sa_family_t) + hlen + 1));
    }
    // Host path >= 108 bytes: open parent directory with O_PATH and bind/connect via /proc/self/fd/<fd>/<base>.
    size_t slash = hlen;
    while (slash > 0 && host[slash - 1] != '/') --slash;
    if (slash == 0 || slash == hlen) return -ENAMETOOLONG;
    const char* base = host + slash;
    char parent[kMaxPath];
    if (slash == 1) {
        parent[0] = '/';
        parent[1] = '\0';
    } else {
        rt_memcpy(parent, host, slash - 1);
        parent[slash - 1] = '\0';
    }
    long dfd = raw_syscall4(__NR_openat, AT_FDCWD, reinterpret_cast<long>(parent), O_PATH | O_CLOEXEC, 0);
    if (dfd < 0) return dfd;
    char num[24];
    rt_u64_to_dec(static_cast<uint64_t>(dfd), num, sizeof(num));
    nsun.sun_path[0] = '\0';
    bool fit = rt_str_append(nsun.sun_path, sizeof(nsun.sun_path), "/proc/self/fd/") &&
               rt_str_append(nsun.sun_path, sizeof(nsun.sun_path), num) &&
               rt_str_append(nsun.sun_path, sizeof(nsun.sun_path), "/") &&
               rt_str_append(nsun.sun_path, sizeof(nsun.sun_path), base);
    if (!fit) {
        raw_syscall1(__NR_close, dfd);
        return -ENAMETOOLONG;
    }
    size_t plen2 = rt_strlen(nsun.sun_path);
    long r = raw_syscall3(nr, sockfd, reinterpret_cast<long>(&nsun),
                          static_cast<long>(sizeof(sa_family_t) + plen2 + 1));
    raw_syscall1(__NR_close, dfd);
    return r;
}

long handle_mprotect_exec(uint64_t addr, uint64_t len, int prot) {
    long r = raw_syscall3(__NR_mprotect, static_cast<long>(addr), static_cast<long>(len), prot);
    if (r == -EACCES && (prot & PROT_EXEC) && len > 0) {
        // Fallback when SELinux blocks execmod on a modified file-backed page:
        // copy into anonymous RW memory, then transition to requested prot.
        long anon = raw_syscall6(__NR_mmap, 0, static_cast<long>(len), PROT_READ | PROT_WRITE,
                                 MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
        if (anon >= 0 || anon <= -4096) {
            rt_memcpy(reinterpret_cast<void*>(anon), reinterpret_cast<const void*>(addr), len);
            long fixed = raw_syscall5(__NR_mremap, anon, static_cast<long>(len), static_cast<long>(len),
                                      MREMAP_MAYMOVE | MREMAP_FIXED, static_cast<long>(addr));
            if (fixed == static_cast<long>(addr)) {
                return raw_syscall3(__NR_mprotect, static_cast<long>(addr), static_cast<long>(len), prot);
            }
            raw_syscall2(__NR_munmap, anon, static_cast<long>(len));
        }
    }
    return r;
}

long dispatch_syscall(ucontext_t* uc) {
    const long nr = uc_nr(uc);
    const long a0 = uc_arg(uc, 0);
    const long a1 = uc_arg(uc, 1);
    const long a2 = uc_arg(uc, 2);
    const long a3 = uc_arg(uc, 3);
    const long a4 = uc_arg(uc, 4);
    const long a5 = uc_arg(uc, 5);

    switch (nr) {
        // ---- Path *at syscalls ----
        case __NR_openat:
            return handle_openat(static_cast<int>(a0), reinterpret_cast<const char*>(a1),
                                 static_cast<int>(a2), static_cast<uint32_t>(a3));
#ifdef __NR_openat2
        case __NR_openat2: {
            if (!a2 || a3 < 24) return -EINVAL;
            auto* how = reinterpret_cast<const struct open_how*>(a2);
            return handle_openat(static_cast<int>(a0), reinterpret_cast<const char*>(a1),
                                 static_cast<int>(how->flags), static_cast<uint32_t>(how->mode));
        }
#endif
        case __NR_newfstatat:
            return handle_newfstatat(static_cast<int>(a0), reinterpret_cast<const char*>(a1),
                                     reinterpret_cast<KernelStat*>(a2), static_cast<int>(a3));
#ifdef __NR_statx
        case __NR_statx:
            return handle_statx(static_cast<int>(a0), reinterpret_cast<const char*>(a1),
                                static_cast<int>(a2), static_cast<uint32_t>(a3),
                                reinterpret_cast<KernelStatx*>(a4));
#endif
        case __NR_faccessat: {
            char host[kMaxPath];
            int rc = resolve_path(static_cast<int>(a0), reinterpret_cast<const char*>(a1), host, sizeof(host), true);
            if (rc < 0) return rc;
            return raw_syscall3(__NR_faccessat, AT_FDCWD, reinterpret_cast<long>(host), a2);
        }
#ifdef __NR_faccessat2
        case __NR_faccessat2: {
            char host[kMaxPath];
            bool follow = (a3 & AT_SYMLINK_NOFOLLOW) == 0;
            int rc = resolve_path(static_cast<int>(a0), reinterpret_cast<const char*>(a1), host, sizeof(host), follow);
            if (rc < 0) return rc;
            return raw_syscall4(__NR_faccessat2, AT_FDCWD, reinterpret_cast<long>(host), a2, a3);
        }
#endif
        case __NR_readlinkat:
            return handle_readlinkat(static_cast<int>(a0), reinterpret_cast<const char*>(a1),
                                     reinterpret_cast<char*>(a2), static_cast<size_t>(a3));
        case __NR_mkdirat: {
            char host[kMaxPath];
            int rc = resolve_path(static_cast<int>(a0), reinterpret_cast<const char*>(a1), host, sizeof(host), false);
            if (rc < 0) return rc;
            long r = raw_syscall3(__NR_mkdirat, AT_FDCWD, reinterpret_cast<long>(host), a2 | 0700);
            if (r == 0 && g_state.fakeroot && is_inside_rootfs(host)) {
                sys_fakeroot_fchmodat(static_cast<int>(a0), reinterpret_cast<const char*>(a1), static_cast<uint32_t>(a2), 0);
            }
            return r;
        }
        case __NR_unlinkat: {
            char host[kMaxPath];
            int rc = resolve_path(static_cast<int>(a0), reinterpret_cast<const char*>(a1), host, sizeof(host), false);
            if (rc < 0) return rc;
            return raw_syscall3(__NR_unlinkat, AT_FDCWD, reinterpret_cast<long>(host), a2);
        }
        case __NR_renameat:
#ifdef __NR_renameat2
        case __NR_renameat2:
#endif
        {
            char h1[kMaxPath], h2[kMaxPath];
            int rc1 = resolve_path(static_cast<int>(a0), reinterpret_cast<const char*>(a1), h1, sizeof(h1), false);
            if (rc1 < 0) return rc1;
            int rc2 = resolve_path(static_cast<int>(a2), reinterpret_cast<const char*>(a3), h2, sizeof(h2), false);
            if (rc2 < 0) return rc2;
#ifdef __NR_renameat2
            if (nr == __NR_renameat2) {
                return raw_syscall5(__NR_renameat2, AT_FDCWD, reinterpret_cast<long>(h1),
                                    AT_FDCWD, reinterpret_cast<long>(h2), a4);
            }
#endif
            return raw_syscall4(__NR_renameat, AT_FDCWD, reinterpret_cast<long>(h1),
                                AT_FDCWD, reinterpret_cast<long>(h2));
        }
        case __NR_linkat: {
            char h1[kMaxPath], h2[kMaxPath];
            bool follow = (a4 & AT_SYMLINK_FOLLOW) != 0;
            int rc1 = resolve_path(static_cast<int>(a0), reinterpret_cast<const char*>(a1), h1, sizeof(h1), follow);
            if (rc1 < 0) return rc1;
            int rc2 = resolve_path(static_cast<int>(a2), reinterpret_cast<const char*>(a3), h2, sizeof(h2), false);
            if (rc2 < 0) return rc2;
            return raw_syscall5(__NR_linkat, AT_FDCWD, reinterpret_cast<long>(h1),
                                AT_FDCWD, reinterpret_cast<long>(h2), a4);
        }
        case __NR_symlinkat: {
            // Do NOT rewrite target (a0) — symlinks store virtual guest paths!
            char hlink[kMaxPath];
            int rc = resolve_path(static_cast<int>(a1), reinterpret_cast<const char*>(a2), hlink, sizeof(hlink), false);
            if (rc < 0) return rc;
            return raw_syscall3(__NR_symlinkat, a0, AT_FDCWD, reinterpret_cast<long>(hlink));
        }
        case __NR_mknodat:
            return sys_fakeroot_mknodat(static_cast<int>(a0), reinterpret_cast<const char*>(a1),
                                        static_cast<uint32_t>(a2), static_cast<uint64_t>(a3));
        case __NR_fchmodat:
            return sys_fakeroot_fchmodat(static_cast<int>(a0), reinterpret_cast<const char*>(a1),
                                         static_cast<uint32_t>(a2), 0);
#ifdef __NR_fchmodat2
        case __NR_fchmodat2:
            return sys_fakeroot_fchmodat(static_cast<int>(a0), reinterpret_cast<const char*>(a1),
                                         static_cast<uint32_t>(a2), static_cast<int>(a3));
#endif
        case __NR_fchownat:
            return sys_fakeroot_fchownat(static_cast<int>(a0), reinterpret_cast<const char*>(a1),
                                         static_cast<uint32_t>(a2), static_cast<uint32_t>(a3),
                                         static_cast<int>(a4));
        case __NR_utimensat: {
            if (!a1) return raw_syscall4(__NR_utimensat, a0, 0, a2, a3);
            bool follow = (a3 & AT_SYMLINK_NOFOLLOW) == 0;
            char host[kMaxPath];
            int rc = resolve_path(static_cast<int>(a0), reinterpret_cast<const char*>(a1), host, sizeof(host), follow);
            if (rc < 0) return rc;
            return raw_syscall4(__NR_utimensat, AT_FDCWD, reinterpret_cast<long>(host), a2, a3);
        }
        case __NR_statfs: {
            char host[kMaxPath];
            int rc = resolve_path(AT_FDCWD, reinterpret_cast<const char*>(a0), host, sizeof(host), true);
            if (rc < 0) return rc;
            return raw_syscall2(__NR_statfs, reinterpret_cast<long>(host), a1);
        }
        case __NR_truncate: {
            char host[kMaxPath];
            int rc = resolve_path(AT_FDCWD, reinterpret_cast<const char*>(a0), host, sizeof(host), true);
            if (rc < 0) return rc;
            return raw_syscall2(__NR_truncate, reinterpret_cast<long>(host), a1);
        }
        case __NR_chdir: return handle_chdir(reinterpret_cast<const char*>(a0));
        case __NR_getcwd: return handle_getcwd(reinterpret_cast<char*>(a0), static_cast<size_t>(a1));
        case __NR_chroot: return 0;
        case __NR_mount:
        case __NR_umount2: return 0;
        case __NR_uname: {
            long result = raw_syscall1(nr, a0);
            if (!result && g_state.hostname[0]) {
                auto* sys = reinterpret_cast<struct utsname*>(a0);
                rt_memset(sys->nodename, 0, sizeof(sys->nodename));
                rt_str_copy(sys->nodename, sizeof(sys->nodename), g_state.hostname);
            }
            return result;
        }
#if defined(__ANDROID__) && defined(__NR_accept) && defined(__NR_accept4)
        // Android exposes accept4. A zero flags argument implements the
        // legacy glibc accept ABI, including its blocking and fd semantics.
        case __NR_accept:
            return raw_syscall4(__NR_accept4, a0, a1, a2, 0);
#endif
        case __NR_bind:
        case __NR_connect:
            return handle_unix_sockaddr(nr, static_cast<int>(a0),
                                        reinterpret_cast<const struct sockaddr*>(a1),
                                        static_cast<uint32_t>(a2));

        // ---- Legacy non-*at syscalls (x86_64) ----
#ifdef __NR_open
        case __NR_open:
            return handle_openat(AT_FDCWD, reinterpret_cast<const char*>(a0),
                                 static_cast<int>(a1), static_cast<uint32_t>(a2));
#endif
#ifdef __NR_creat
        case __NR_creat:
            return handle_openat(AT_FDCWD, reinterpret_cast<const char*>(a0),
                                 O_CREAT | O_WRONLY | O_TRUNC, static_cast<uint32_t>(a1));
#endif
#ifdef __NR_stat
        case __NR_stat:
            return handle_newfstatat(AT_FDCWD, reinterpret_cast<const char*>(a0),
                                     reinterpret_cast<KernelStat*>(a1), 0);
#endif
#ifdef __NR_lstat
        case __NR_lstat:
            return handle_newfstatat(AT_FDCWD, reinterpret_cast<const char*>(a0),
                                     reinterpret_cast<KernelStat*>(a1), AT_SYMLINK_NOFOLLOW);
#endif
#ifdef __NR_access
        case __NR_access: {
            char host[kMaxPath];
            int rc = resolve_path(AT_FDCWD, reinterpret_cast<const char*>(a0), host, sizeof(host), true);
            if (rc < 0) return rc;
            return raw_syscall3(__NR_faccessat, AT_FDCWD, reinterpret_cast<long>(host), a1);
        }
#endif
#ifdef __NR_readlink
        case __NR_readlink:
            return handle_readlinkat(AT_FDCWD, reinterpret_cast<const char*>(a0),
                                     reinterpret_cast<char*>(a1), static_cast<size_t>(a2));
#endif
#ifdef __NR_mkdir
        case __NR_mkdir: {
            char host[kMaxPath];
            int rc = resolve_path(AT_FDCWD, reinterpret_cast<const char*>(a0), host, sizeof(host), false);
            if (rc < 0) return rc;
            return raw_syscall3(__NR_mkdirat, AT_FDCWD, reinterpret_cast<long>(host), a1 | 0700);
        }
#endif
#ifdef __NR_rmdir
        case __NR_rmdir: {
            char host[kMaxPath];
            int rc = resolve_path(AT_FDCWD, reinterpret_cast<const char*>(a0), host, sizeof(host), false);
            if (rc < 0) return rc;
            return raw_syscall3(__NR_unlinkat, AT_FDCWD, reinterpret_cast<long>(host), AT_REMOVEDIR);
        }
#endif
#ifdef __NR_unlink
        case __NR_unlink: {
            char host[kMaxPath];
            int rc = resolve_path(AT_FDCWD, reinterpret_cast<const char*>(a0), host, sizeof(host), false);
            if (rc < 0) return rc;
            return raw_syscall3(__NR_unlinkat, AT_FDCWD, reinterpret_cast<long>(host), 0);
        }
#endif
#ifdef __NR_rename
        case __NR_rename: {
            char h1[kMaxPath], h2[kMaxPath];
            int rc1 = resolve_path(AT_FDCWD, reinterpret_cast<const char*>(a0), h1, sizeof(h1), false);
            if (rc1 < 0) return rc1;
            int rc2 = resolve_path(AT_FDCWD, reinterpret_cast<const char*>(a1), h2, sizeof(h2), false);
            if (rc2 < 0) return rc2;
            return raw_syscall4(__NR_renameat, AT_FDCWD, reinterpret_cast<long>(h1), AT_FDCWD, reinterpret_cast<long>(h2));
        }
#endif
#ifdef __NR_link
        case __NR_link: {
            char h1[kMaxPath], h2[kMaxPath];
            int rc1 = resolve_path(AT_FDCWD, reinterpret_cast<const char*>(a0), h1, sizeof(h1), false);
            if (rc1 < 0) return rc1;
            int rc2 = resolve_path(AT_FDCWD, reinterpret_cast<const char*>(a1), h2, sizeof(h2), false);
            if (rc2 < 0) return rc2;
            return raw_syscall5(__NR_linkat, AT_FDCWD, reinterpret_cast<long>(h1), AT_FDCWD, reinterpret_cast<long>(h2), 0);
        }
#endif
#ifdef __NR_symlink
        case __NR_symlink: {
            char hlink[kMaxPath];
            int rc = resolve_path(AT_FDCWD, reinterpret_cast<const char*>(a1), hlink, sizeof(hlink), false);
            if (rc < 0) return rc;
            return raw_syscall3(__NR_symlinkat, a0, AT_FDCWD, reinterpret_cast<long>(hlink));
        }
#endif
#ifdef __NR_mknod
        case __NR_mknod:
            return sys_fakeroot_mknodat(AT_FDCWD, reinterpret_cast<const char*>(a0),
                                        static_cast<uint32_t>(a1), static_cast<uint64_t>(a2));
#endif
#ifdef __NR_chmod
        case __NR_chmod:
            return sys_fakeroot_fchmodat(AT_FDCWD, reinterpret_cast<const char*>(a0),
                                         static_cast<uint32_t>(a1), 0);
#endif
#ifdef __NR_chown
        case __NR_chown:
            return sys_fakeroot_fchownat(AT_FDCWD, reinterpret_cast<const char*>(a0),
                                         static_cast<uint32_t>(a1), static_cast<uint32_t>(a2), 0);
#endif
#ifdef __NR_lchown
        case __NR_lchown:
            return sys_fakeroot_fchownat(AT_FDCWD, reinterpret_cast<const char*>(a0),
                                         static_cast<uint32_t>(a1), static_cast<uint32_t>(a2), AT_SYMLINK_NOFOLLOW);
#endif

        // ---- Program execution (User-Space ELF + #! loader) ----
        case __NR_execve: {
            int rc = load_and_exec(AT_FDCWD,
                                   reinterpret_cast<const char*>(a0),
                                   reinterpret_cast<const char* const*>(a1),
                                   reinterpret_cast<const char* const*>(a2),
                                   0, uc, nullptr);
            if (rc == 0) return -0x7FFFFFFF;  // Sentinel: uc already replaced!
            return rc;
        }
#ifdef __NR_execveat
        case __NR_execveat: {
            int rc = load_and_exec(static_cast<int>(a0),
                                   reinterpret_cast<const char*>(a1),
                                   reinterpret_cast<const char* const*>(a2),
                                   reinterpret_cast<const char* const*>(a3),
                                   static_cast<int>(a4), uc, nullptr);
            if (rc == 0) return -0x7FFFFFFF;
            return rc;
        }
#endif

        // ---- Fakeroot ----
        case __NR_fstat: {
            long r = raw_syscall2(__NR_fstat, a0, a1);
            if (r == 0) fakeroot_patch_kstat(nullptr, static_cast<int>(a0), false, reinterpret_cast<KernelStat*>(a1));
            return r;
        }
        case __NR_fchmod: return sys_fakeroot_fchmod(static_cast<int>(a0), static_cast<uint32_t>(a1));
        case __NR_fchown: return sys_fakeroot_fchown(static_cast<int>(a0), static_cast<uint32_t>(a1), static_cast<uint32_t>(a2));
        case __NR_getuid:
        case __NR_geteuid:
        case __NR_getresuid:
        case __NR_getgid:
        case __NR_getegid:
        case __NR_getresgid:
        case __NR_setuid:
        case __NR_setgid:
        case __NR_setreuid:
        case __NR_setregid:
        case __NR_setresuid:
        case __NR_setresgid:
        case __NR_setgroups:
        case __NR_getgroups:
        case __NR_capget:
        case __NR_capset:
            return sys_fakeroot_id(nr, uc);

        // ---- mprotect (only trapped when PROT_EXEC is set) ----
        case __NR_mprotect:
            return handle_mprotect_exec(static_cast<uint64_t>(a0), static_cast<uint64_t>(a1), static_cast<int>(a2));

        // ---- Guard SIGSYS and nested seccomp ----
        case __NR_rt_sigaction:
            if (static_cast<int>(a0) == SIGSYS) return 0;  // Never let guest overwrite our handler!
            return raw_syscall4(__NR_rt_sigaction, a0, a1, a2, a3);
        case __NR_rt_sigprocmask: {
            if (a3 != 8) return -EINVAL;
            uint64_t cur = 0;
            memcpy(&cur, &uc->uc_sigmask, sizeof(cur));
            if (a2) {
                memcpy(reinterpret_cast<void*>(a2), &cur, sizeof(cur));
            }
            if (a1) {
                uint64_t set = 0;
                memcpy(&set, reinterpret_cast<const void*>(a1), sizeof(set));
                switch (static_cast<int>(a0)) {
                    case SIG_BLOCK:   cur |= set; break;
                    case SIG_UNBLOCK: cur &= ~set; break;
                    case SIG_SETMASK: cur = set; break;
                    default:          return -EINVAL;
                }
                constexpr uint64_t kUnblockable = kSigBitSys | (1ull << (SIGKILL - 1)) | (1ull << (SIGSTOP - 1));
                cur &= ~kUnblockable;  // Never let guest block SIGSYS/SIGKILL/SIGSTOP!
                memcpy(&uc->uc_sigmask, &cur, sizeof(cur));
            }
            return 0;
        }
        case __NR_rt_sigsuspend: {
            if (a0 && a1 >= 8) {
                uint64_t copy = *reinterpret_cast<const uint64_t*>(a0);
                copy &= ~kSigBitSys;
                return raw_syscall2(__NR_rt_sigsuspend, reinterpret_cast<long>(&copy), a1);
            }
            return raw_syscall2(__NR_rt_sigsuspend, a0, a1);
        }
#ifdef __NR_seccomp
        case __NR_seccomp:
            return -ENOSYS;
#endif
#ifdef __NR_rseq
        case __NR_rseq:
            return -ENOSYS;
#endif
#ifdef __NR_vfork
        case __NR_vfork:
            // Convert vfork into COW fork so user-space execve never unmaps parent VMAs.
            return raw_syscall5(__NR_clone, SIGCHLD, 0, 0, 0, 0);
#endif
#ifdef __NR_clone3
        case __NR_clone3:
            // Force glibc/userspace fallback to clone(), preventing CLONE_CLEAR_SIGHAND
            // from wiping our SIGSYS handler and letting BPF filter flags directly.
            return -ENOSYS;
#endif
        case __NR_clone: {
            uint64_t flags = static_cast<uint64_t>(a0);
            uint64_t child_stack = static_cast<uint64_t>(a1);
            if ((flags & CLONE_THREAD) == 0 && (flags & (CLONE_VM | CLONE_VFORK)) != 0) {
                flags &= ~static_cast<uint64_t>(CLONE_VM | CLONE_VFORK | CLONE_SIGHAND);
                // Pass child_stack=0 to kernel clone so the child safely unwinds
                // plx_on_sigsys on its COW copy of the altstack, then restore child_stack
                // in ucontext before rt_sigreturn!
                long r = raw_syscall5(__NR_clone, static_cast<long>(flags), 0, a2, a3, a4);
                if (r == 0 && child_stack != 0) {
                    uc_set_sp(uc, child_stack);
                }
                return r;
            }
            return raw_syscall5(__NR_clone, a0, a1, a2, a3, a4);
        }
#ifdef __NR_inotify_add_watch
        case __NR_inotify_add_watch: {
            char host[kMaxPath];
            int rc = resolve_path(AT_FDCWD, reinterpret_cast<const char*>(a1), host, sizeof(host), true);
            if (rc < 0) return rc;
            return raw_syscall3(__NR_inotify_add_watch, a0, reinterpret_cast<long>(host), a2);
        }
#endif
        case __NR_prctl:
            if (a0 == PR_SET_SECCOMP) return -ENOSYS;
            if (a0 == PR_GET_SECCOMP) return 0;
            if (a0 == PR_SET_NO_NEW_PRIVS) return 0;
            return raw_syscall5(__NR_prctl, a0, a1, a2, a3, a4);

        // ---- SysV SHM ----
        case __NR_shmget: return sys_shmget(static_cast<int>(a0), static_cast<size_t>(a1), static_cast<int>(a2));
        case __NR_shmat: return sys_shmat(static_cast<int>(a0), reinterpret_cast<const void*>(a1), static_cast<int>(a2));
        case __NR_shmdt: return sys_shmdt(reinterpret_cast<const void*>(a0));
        case __NR_shmctl: return sys_shmctl(static_cast<int>(a0), static_cast<int>(a1), reinterpret_cast<void*>(a2));

        default:
            return raw_syscall6(nr, a0, a1, a2, a3, a4, a5);
    }
}

}  // namespace

}  // namespace plx

extern "C" void plx_on_sigsys(int, siginfo_t* info, void* ucv) {
    auto* uc = static_cast<ucontext_t*>(ucv);
    // Never retry a syscall rejected by an inherited filter. Retrying in
    // this handler recursively delivers SIGSYS until the stack is exhausted.
    if (!info || info->si_errno != plx::kGuestTrap) {
        plx::uc_set_ret(uc, -ENOSYS);
        return;
    }
    long ret = plx::dispatch_syscall(uc);
    if (ret != -0x7FFFFFFF) {
        plx::uc_set_ret(uc, ret);
    }
}
