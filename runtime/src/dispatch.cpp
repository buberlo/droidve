// Modified for DroidVE on 2026-12-30. See NOTICE for upstream attribution.
#include "seccomp.hpp"
#include <errno.h>
#include <fcntl.h>
#include <linux/openat2.h>
#include <linux/sched.h>
#include <signal.h>
#include <linux/memfd.h>
#include <linux/prctl.h>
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

#include <atomic>

namespace plx {

namespace {

constexpr uint64_t kSigBitSys = 1ull << (SIGSYS - 1);

bool is_self_proc_file(const char* vpath, const char* leaf) {
    if (rt_strncmp(vpath, "/proc/self/", 11) == 0) return rt_strcmp(vpath + 11, leaf) == 0;
    if (rt_strncmp(vpath, "/proc/thread-self/", 18) == 0) return rt_strcmp(vpath + 18, leaf) == 0;
    if (rt_strncmp(vpath, "/proc/", 6) != 0) return false;
    uint64_t pid = 0;
    const char* p = vpath + 6;
    int cur = static_cast<int>(raw_syscall0(__NR_getpid));
    if (!rt_dec_to_u64(p, pid) || static_cast<int>(pid) != cur) return false;
    while (*p >= '0' && *p <= '9') ++p;
    if (*p != '/') return false;
    return rt_strcmp(p + 1, leaf) == 0;
}

long open_guest_bytes(int flags, const char* name, uint64_t base, uint64_t len) {
    if ((flags & O_ACCMODE) != O_RDONLY) return -EACCES;
    if (!base || len == 0) return -ENOENT;
    long fd = raw_syscall2(__NR_memfd_create, reinterpret_cast<long>(name),
                           (flags & O_CLOEXEC) ? MFD_CLOEXEC : 0);
    if (fd < 0) return fd;
    const char* data = reinterpret_cast<const char*>(base);
    size_t left = static_cast<size_t>(len);
    while (left) {
        long n = raw_syscall3(__NR_write, fd, reinterpret_cast<long>(data), static_cast<long>(left));
        if (n <= 0) {
            raw_syscall1(__NR_close, fd);
            return n < 0 ? n : -EIO;
        }
        data += n;
        left -= static_cast<size_t>(n);
    }
    raw_syscall3(__NR_lseek, fd, 0, SEEK_SET);
    return fd;
}

long open_guest_cmdline(int flags) {
    return open_guest_bytes(flags, "cmdline", g_state.cmdline_base, g_state.cmdline_len);
}

long open_guest_auxv(int flags) {
    return open_guest_bytes(flags, "auxv", g_state.auxv_base, g_state.auxv_len);
}

// rustix reads AT_EXECFN with prctl(PR_GET_AUXV), which returns the kernel's
// saved vector from the runtime exec. That vector still names droidve-runtime.
long handle_get_auxv(void* buf, size_t size) {
    if (!buf) return -EFAULT;
    if (!g_state.auxv_base || g_state.auxv_len == 0) return -ENOENT;
    size_t full = static_cast<size_t>(g_state.auxv_len);
    size_t copy = size < full ? size : full;
    rt_memcpy(buf, reinterpret_cast<const void*>(g_state.auxv_base), copy);
    return static_cast<long>(full);
}

void rewrite_maps_path(char* path, size_t cap) {
    if (g_state.runtime_exe[0] && rt_strcmp(path, g_state.runtime_exe) == 0 && g_state.exe_vpath[0] == '/') {
        rt_str_copy(path, cap, g_state.exe_vpath);
        return;
    }
    char guest[kMaxPath];
    if (host_to_guest_path(path, guest, sizeof(guest)) == 0) rt_str_copy(path, cap, guest);
}

long open_guest_maps(int flags) {
    if ((flags & O_ACCMODE) != O_RDONLY) return -EACCES;
    long src = raw_syscall4(__NR_openat, AT_FDCWD, reinterpret_cast<long>("/proc/self/maps"), O_RDONLY | O_CLOEXEC, 0);
    if (src < 0) return src;
    constexpr size_t kCap = 1 << 20;
    long mapped = raw_syscall6(__NR_mmap, 0, static_cast<long>(kCap), PROT_READ | PROT_WRITE,
                               MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
    if (mapped < 0 && mapped > -4096) {
        raw_syscall1(__NR_close, src);
        return mapped;
    }
    char* in = reinterpret_cast<char*>(mapped);
    size_t n = 0;
    while (n + 1 < kCap) {
        long r = raw_syscall3(__NR_read, src, reinterpret_cast<long>(in + n), static_cast<long>(kCap - 1 - n));
        if (r < 0) {
            raw_syscall2(__NR_munmap, mapped, static_cast<long>(kCap));
            raw_syscall1(__NR_close, src);
            return r;
        }
        if (r == 0) break;
        n += static_cast<size_t>(r);
    }
    raw_syscall1(__NR_close, src);
    in[n] = '\0';

    long outm = raw_syscall6(__NR_mmap, 0, static_cast<long>(kCap), PROT_READ | PROT_WRITE,
                             MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
    if (outm < 0 && outm > -4096) {
        raw_syscall2(__NR_munmap, mapped, static_cast<long>(kCap));
        return outm;
    }
    char* out = reinterpret_cast<char*>(outm);
    size_t used = 0;
    char* line = in;
    while (*line && used + 1 < kCap) {
        char* nl = line;
        while (*nl && *nl != '\n') ++nl;
        char saved = *nl;
        *nl = '\0';
        char* path = nullptr;
        for (char* p = line; *p; ++p) {
            if (*p == '/' && (p == line || p[-1] == ' ')) path = p;
        }
        char rewritten[kMaxPath];
        if (path && rt_strlen(path) < sizeof(rewritten)) {
            rt_str_copy(rewritten, sizeof(rewritten), path);
            rewrite_maps_path(rewritten, sizeof(rewritten));
            size_t prefix = static_cast<size_t>(path - line);
            if (used + prefix + rt_strlen(rewritten) + 2 < kCap) {
                rt_memcpy(out + used, line, prefix);
                used += prefix;
                size_t plen = rt_strlen(rewritten);
                rt_memcpy(out + used, rewritten, plen);
                used += plen;
            }
        } else if (used + rt_strlen(line) + 2 < kCap) {
            size_t llen = rt_strlen(line);
            rt_memcpy(out + used, line, llen);
            used += llen;
        }
        out[used++] = '\n';
        *nl = saved;
        line = saved ? nl + 1 : nl;
    }
    raw_syscall2(__NR_munmap, mapped, static_cast<long>(kCap));
    long fd = open_guest_bytes(flags, "maps", static_cast<uint64_t>(outm), used);
    raw_syscall2(__NR_munmap, outm, static_cast<long>(kCap));
    return fd;
}

// Rust and other guests install a minimum-size alternate stack. SIGSYS uses
// SA_ONSTACK, and resolve_path does not fit on that stack. Enlarge undersized
// stacks and keep reporting the stack the guest asked for.
struct AltView {
    int tid;
    uint64_t owned;
    uint64_t owned_size;
    void* guest_sp;
    size_t guest_size;
    bool used;
};

constexpr size_t kAltViews = 128;
AltView g_alt_views[kAltViews];
std::atomic<uint32_t> g_alt_lock{0};

void alt_lock() {
    while (g_alt_lock.exchange(1, std::memory_order_acquire) != 0) {
    }
}
void alt_unlock() { g_alt_lock.store(0, std::memory_order_release); }

int current_tid() { return static_cast<int>(raw_syscall0(__NR_gettid)); }

AltView* find_alt_view(int tid, bool create) {
    AltView* free_slot = nullptr;
    for (size_t i = 0; i < kAltViews; ++i) {
        if (g_alt_views[i].used && g_alt_views[i].tid == tid) return &g_alt_views[i];
        if (!g_alt_views[i].used && !free_slot) free_slot = &g_alt_views[i];
    }
    if (!create || !free_slot) return nullptr;
    free_slot->tid = tid;
    free_slot->used = true;
    free_slot->owned = 0;
    free_slot->owned_size = 0;
    free_slot->guest_sp = nullptr;
    free_slot->guest_size = 0;
    return free_slot;
}

void fill_old_altstack(stack_t* old_ss, const stack_t& kernel_old, const AltView* view) {
    if (!old_ss) return;
    if (view && view->owned) {
        old_ss->ss_sp = view->guest_sp;
        old_ss->ss_size = view->guest_size;
        old_ss->ss_flags = kernel_old.ss_flags;
    } else {
        *old_ss = kernel_old;
    }
}

void drop_alt_view(AltView* view) {
    if (!view) return;
    if (view->owned) {
        raw_syscall2(__NR_munmap, static_cast<long>(view->owned), static_cast<long>(view->owned_size));
    }
    view->used = false;
    view->owned = 0;
    view->owned_size = 0;
}

long handle_sigaltstack(const stack_t* ss, stack_t* old_ss) {
    const int tid = current_tid();
    stack_t kernel_old{};
    if (!ss) {
        long r = raw_syscall2(__NR_sigaltstack, 0, reinterpret_cast<long>(&kernel_old));
        if (r == 0 && old_ss) {
            alt_lock();
            fill_old_altstack(old_ss, kernel_old, find_alt_view(tid, false));
            alt_unlock();
        }
        return r;
    }

    stack_t req = *ss;
    if (req.ss_flags & SS_DISABLE) {
        long r = raw_syscall2(__NR_sigaltstack, reinterpret_cast<long>(&req),
                              reinterpret_cast<long>(old_ss ? &kernel_old : nullptr));
        if (r == 0) {
            alt_lock();
            AltView* view = find_alt_view(tid, false);
            fill_old_altstack(old_ss, kernel_old, view);
            drop_alt_view(view);
            alt_unlock();
        }
        return r;
    }

    stack_t installed = req;
    uint64_t owned = 0;
    if (req.ss_size < kAltStackSize) {
        long mapped = raw_syscall6(__NR_mmap, 0, static_cast<long>(kAltStackSize),
                                   PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
        if (mapped < 0 && mapped > -4096) return mapped;
        owned = static_cast<uint64_t>(mapped);
        installed.ss_sp = reinterpret_cast<void*>(owned);
        installed.ss_size = kAltStackSize;
        installed.ss_flags = req.ss_flags & ~SS_DISABLE;
    }

    long r = raw_syscall2(__NR_sigaltstack, reinterpret_cast<long>(&installed),
                          reinterpret_cast<long>(old_ss ? &kernel_old : nullptr));
    if (r < 0) {
        if (owned) raw_syscall2(__NR_munmap, static_cast<long>(owned), static_cast<long>(kAltStackSize));
        return r;
    }

    alt_lock();
    AltView* view = find_alt_view(tid, owned != 0);
    fill_old_altstack(old_ss, kernel_old, view);
    if (view && view->owned && view->owned != owned) {
        raw_syscall2(__NR_munmap, static_cast<long>(view->owned), static_cast<long>(view->owned_size));
        view->owned = 0;
        view->owned_size = 0;
    }
    if (owned && view) {
        view->owned = owned;
        view->owned_size = kAltStackSize;
        view->guest_sp = req.ss_sp;
        view->guest_size = req.ss_size;
    } else if (owned) {
        // Table full: keep the enlarged stack installed and leave it untracked.
    } else if (view) {
        drop_alt_view(view);
    }
    alt_unlock();
    return 0;
}

long handle_openat(int dirfd, const char* path, int flags, uint32_t mode) {
    char host[kMaxPath];
    char vpath[kMaxPath];
    bool follow = (flags & O_NOFOLLOW) == 0;
    int rc = resolve_path(dirfd, path, host, sizeof(host), follow, nullptr, vpath, sizeof(vpath));
    if (rc < 0) return rc;
    if (is_self_proc_file(vpath, "cmdline")) return open_guest_cmdline(flags);
    if (is_self_proc_file(vpath, "auxv")) return open_guest_auxv(flags);
    if (is_self_proc_file(vpath, "maps")) return open_guest_maps(flags);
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
        case __NR_sigaltstack:
            return handle_sigaltstack(reinterpret_cast<const stack_t*>(a0),
                                      reinterpret_cast<stack_t*>(a1));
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
#ifdef PR_GET_AUXV
            if (a0 == PR_GET_AUXV) return handle_get_auxv(reinterpret_cast<void*>(a1), static_cast<size_t>(a2));
#endif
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

void reset_altstack_views() {
    alt_lock();
    for (size_t i = 0; i < kAltViews; ++i) drop_alt_view(&g_alt_views[i]);
    alt_unlock();
}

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
