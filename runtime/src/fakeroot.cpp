#include "fakeroot.hpp"

#include <errno.h>
#include <fcntl.h>
#include <sys/stat.h>

#include "arch.hpp"
#include "path.hpp"
#include "rt_util.hpp"
#include "state.hpp"

namespace plx {

namespace {

bool read_xattr(const char* host_path, int fd, bool nofollow, PlxStatXattr& out) {
    long r;
    if (host_path) {
        if (!is_inside_rootfs(host_path)) return false;
        r = raw_syscall4(nofollow ? __NR_lgetxattr : __NR_getxattr,
                         reinterpret_cast<long>(host_path),
                         reinterpret_cast<long>(kPlxStatXattr),
                         reinterpret_cast<long>(&out),
                         sizeof(out));
    } else if (fd >= 0) {
        r = raw_syscall4(__NR_fgetxattr,
                         fd,
                         reinterpret_cast<long>(kPlxStatXattr),
                         reinterpret_cast<long>(&out),
                         sizeof(out));
    } else {
        return false;
    }
    return r == static_cast<long>(sizeof(out)) && out.magic == kPlxStatMagic;
}

long write_xattr(const char* host_path, int fd, bool nofollow, const PlxStatXattr& in) {
    if (host_path) {
        if (!is_inside_rootfs(host_path)) return 0;
        return raw_syscall5(nofollow ? __NR_lsetxattr : __NR_setxattr,
                            reinterpret_cast<long>(host_path),
                            reinterpret_cast<long>(kPlxStatXattr),
                            reinterpret_cast<long>(&in),
                            sizeof(in),
                            0);
    }
    if (fd >= 0) {
        return raw_syscall5(__NR_fsetxattr,
                            fd,
                            reinterpret_cast<long>(kPlxStatXattr),
                            reinterpret_cast<long>(&in),
                            sizeof(in),
                            0);
    }
    return -EBADF;
}

bool get_base_stat(const char* host_path, int fd, bool nofollow, KernelStat& st) {
    if (host_path) {
        int flags = nofollow ? AT_SYMLINK_NOFOLLOW : 0;
        return raw_syscall4(__NR_newfstatat, AT_FDCWD, reinterpret_cast<long>(host_path),
                            reinterpret_cast<long>(&st), flags) == 0;
    }
    return raw_syscall2(__NR_fstat, fd, reinterpret_cast<long>(&st)) == 0;
}

uint32_t safe_host_mode(uint32_t real_mode, uint32_t req_mode) {
    uint32_t perm = req_mode & 0777u;
    if (S_ISDIR(real_mode)) return perm | 0700u;
    return perm | 0600u;
}

void ignore_enotsup(long& r) {
    if (r == -ENOTSUP || r == -EOPNOTSUPP || r == -EACCES || r == -EPERM) r = 0;
}

}  // namespace

void fakeroot_patch_kstat(const char* host_path, int fd, bool is_lstat, KernelStat* st) {
    if (!g_state.fakeroot || !st) return;
    if (host_path && !is_inside_rootfs(host_path)) return;
    if (!host_path && fd >= 0) {
        char link_path[64], target[kMaxPath], num[24];
        rt_u64_to_dec(static_cast<uint64_t>(fd), num, sizeof(num));
        link_path[0] = '\0';
        rt_str_append(link_path, sizeof(link_path), "/proc/self/fd/");
        rt_str_append(link_path, sizeof(link_path), num);
        long lr = raw_syscall4(__NR_readlinkat, AT_FDCWD, reinterpret_cast<long>(link_path),
                               reinterpret_cast<long>(target), sizeof(target) - 1);
        if (lr <= 0) return;
        target[lr] = '\0';
        if (!is_inside_rootfs(target)) return;
    }

    PlxStatXattr x{};
    if (read_xattr(host_path, fd, is_lstat, x)) {
        st->st_uid = x.uid;
        st->st_gid = x.gid;
        if (x.mode != 0) st->st_mode = x.mode;
    } else {
        st->st_uid = 0;
        st->st_gid = 0;
    }
}

void fakeroot_patch_statx(const char* host_path, int fd, bool nofollow, KernelStatx* stx) {
    if (!g_state.fakeroot || !stx) return;
    if (host_path && !is_inside_rootfs(host_path)) return;
    if (!host_path && fd >= 0) {
        char link_path[64], target[kMaxPath], num[24];
        rt_u64_to_dec(static_cast<uint64_t>(fd), num, sizeof(num));
        link_path[0] = '\0';
        rt_str_append(link_path, sizeof(link_path), "/proc/self/fd/");
        rt_str_append(link_path, sizeof(link_path), num);
        long lr = raw_syscall4(__NR_readlinkat, AT_FDCWD, reinterpret_cast<long>(link_path),
                               reinterpret_cast<long>(target), sizeof(target) - 1);
        if (lr <= 0) return;
        target[lr] = '\0';
        if (!is_inside_rootfs(target)) return;
    }

    PlxStatXattr x{};
    if (read_xattr(host_path, fd, nofollow, x)) {
        stx->stx_uid = x.uid;
        stx->stx_gid = x.gid;
        if (x.mode != 0) stx->stx_mode = static_cast<uint16_t>(x.mode);
    } else {
        stx->stx_uid = 0;
        stx->stx_gid = 0;
    }
}

long sys_fakeroot_fchmodat(int dirfd, const char* guest_path, uint32_t mode, int flags) {
    bool nofollow = (flags & AT_SYMLINK_NOFOLLOW) != 0;
    char host[kMaxPath];
    bool pass = false;
    int rc = resolve_path(dirfd, guest_path, host, sizeof(host), !nofollow, &pass);
    if (rc < 0) return rc;
    if (!g_state.fakeroot || pass) {
        return raw_syscall3(__NR_fchmodat, AT_FDCWD, reinterpret_cast<long>(host), mode & 07777u);
    }

    KernelStat st{};
    if (!get_base_stat(host, -1, nofollow, st)) return -ENOENT;
    PlxStatXattr x{};
    if (!read_xattr(host, -1, nofollow, x)) {
        x.magic = kPlxStatMagic;
        x.uid = 0;
        x.gid = 0;
        x.mode = st.st_mode;
    }
    uint32_t ftype = (x.mode ? x.mode : st.st_mode) & S_IFMT;
    x.mode = ftype | (mode & 07777u);
    long r = write_xattr(host, -1, nofollow, x);
    ignore_enotsup(r);
    if (!nofollow && !S_ISLNK(st.st_mode)) {
        raw_syscall3(__NR_fchmodat, AT_FDCWD, reinterpret_cast<long>(host), safe_host_mode(st.st_mode, mode));
    }
    return r < 0 ? r : 0;
}

long sys_fakeroot_fchmod(int fd, uint32_t mode) {
    if (!g_state.fakeroot) return raw_syscall2(__NR_fchmod, fd, mode & 07777u);
    KernelStat st{};
    if (!get_base_stat(nullptr, fd, false, st)) return -EBADF;
    PlxStatXattr x{};
    if (!read_xattr(nullptr, fd, false, x)) {
        x.magic = kPlxStatMagic;
        x.uid = 0;
        x.gid = 0;
        x.mode = st.st_mode;
    }
    uint32_t ftype = (x.mode ? x.mode : st.st_mode) & S_IFMT;
    x.mode = ftype | (mode & 07777u);
    long r = write_xattr(nullptr, fd, false, x);
    ignore_enotsup(r);
    raw_syscall2(__NR_fchmod, fd, safe_host_mode(st.st_mode, mode));
    return r < 0 ? r : 0;
}

long sys_fakeroot_fchownat(int dirfd, const char* guest_path, uint32_t uid, uint32_t gid, int flags) {
    bool nofollow = (flags & AT_SYMLINK_NOFOLLOW) != 0;
    char host[kMaxPath];
    bool pass = false;
    int rc = resolve_path(dirfd, guest_path, host, sizeof(host), !nofollow, &pass);
    if (rc < 0) return rc;
    if (!g_state.fakeroot || pass) return 0;

    KernelStat st{};
    if (!get_base_stat(host, -1, nofollow, st)) return -ENOENT;
    PlxStatXattr x{};
    if (!read_xattr(host, -1, nofollow, x)) {
        x.magic = kPlxStatMagic;
        x.uid = 0;
        x.gid = 0;
        x.mode = st.st_mode;
    }
    if (uid != 0xFFFFFFFFu) x.uid = uid;
    if (gid != 0xFFFFFFFFu) x.gid = gid;
    long r = write_xattr(host, -1, nofollow, x);
    ignore_enotsup(r);
    return r < 0 ? r : 0;
}

long sys_fakeroot_fchown(int fd, uint32_t uid, uint32_t gid) {
    if (!g_state.fakeroot) return 0;
    KernelStat st{};
    if (!get_base_stat(nullptr, fd, false, st)) return -EBADF;
    PlxStatXattr x{};
    if (!read_xattr(nullptr, fd, false, x)) {
        x.magic = kPlxStatMagic;
        x.uid = 0;
        x.gid = 0;
        x.mode = st.st_mode;
    }
    if (uid != 0xFFFFFFFFu) x.uid = uid;
    if (gid != 0xFFFFFFFFu) x.gid = gid;
    long r = write_xattr(nullptr, fd, false, x);
    ignore_enotsup(r);
    return r < 0 ? r : 0;
}

long sys_fakeroot_mknodat(int dirfd, const char* guest_path, uint32_t mode, uint64_t dev) {
    char host[kMaxPath];
    bool pass = false;
    int rc = resolve_path(dirfd, guest_path, host, sizeof(host), false, &pass);
    if (rc < 0) return rc;
    uint32_t ftype = mode & S_IFMT;
    if (ftype == 0) ftype = S_IFREG;

    if (ftype == S_IFIFO || !g_state.fakeroot || pass) {
        return raw_syscall4(__NR_mknodat, AT_FDCWD, reinterpret_cast<long>(host), mode, static_cast<long>(dev));
    }

    // For character/block devices (disallowed without root), create a placeholder regular file
    // and record the requested S_IFMT | perm in user.plx.stat so dpkg unpack succeeds.
    long fd = raw_syscall4(__NR_openat, AT_FDCWD, reinterpret_cast<long>(host),
                           O_CREAT | O_EXCL | O_WRONLY | O_CLOEXEC, safe_host_mode(S_IFREG, mode));
    if (fd < 0) return fd;
    PlxStatXattr x{kPlxStatMagic, g_state.veuid, g_state.vegid, ftype | (mode & 07777u)};
    long xr = write_xattr(nullptr, static_cast<int>(fd), false, x);
    ignore_enotsup(xr);
    raw_syscall1(__NR_close, fd);
    return xr < 0 ? xr : 0;
}

long sys_fakeroot_id(long nr, ucontext_t* uc) {
    if (!g_state.fakeroot) {
        return raw_syscall3(nr, uc_arg(uc, 0), uc_arg(uc, 1), uc_arg(uc, 2));
    }
    switch (nr) {
        case __NR_getuid: return static_cast<long>(g_state.vuid);
        case __NR_geteuid: return static_cast<long>(g_state.veuid);
        case __NR_getgid: return static_cast<long>(g_state.vgid);
        case __NR_getegid: return static_cast<long>(g_state.vegid);
        case __NR_getresuid: {
            auto* ruid = reinterpret_cast<uint32_t*>(uc_arg(uc, 0));
            auto* euid = reinterpret_cast<uint32_t*>(uc_arg(uc, 1));
            auto* suid = reinterpret_cast<uint32_t*>(uc_arg(uc, 2));
            if (ruid) *ruid = g_state.vuid;
            if (euid) *euid = g_state.veuid;
            if (suid) *suid = g_state.vsuid;
            return 0;
        }
        case __NR_getresgid: {
            auto* rgid = reinterpret_cast<uint32_t*>(uc_arg(uc, 0));
            auto* egid = reinterpret_cast<uint32_t*>(uc_arg(uc, 1));
            auto* sgid = reinterpret_cast<uint32_t*>(uc_arg(uc, 2));
            if (rgid) *rgid = g_state.vgid;
            if (egid) *egid = g_state.vegid;
            if (sgid) *sgid = g_state.vsgid;
            return 0;
        }
        case __NR_setuid: {
            uint32_t u = static_cast<uint32_t>(uc_arg(uc, 0));
            g_state.vuid = g_state.veuid = g_state.vsuid = u;
            return 0;
        }
        case __NR_setgid: {
            uint32_t g = static_cast<uint32_t>(uc_arg(uc, 0));
            g_state.vgid = g_state.vegid = g_state.vsgid = g;
            return 0;
        }
        case __NR_setreuid: {
            uint32_t r = static_cast<uint32_t>(uc_arg(uc, 0));
            uint32_t e = static_cast<uint32_t>(uc_arg(uc, 1));
            if (r != 0xFFFFFFFFu) g_state.vuid = r;
            if (e != 0xFFFFFFFFu) g_state.veuid = e;
            return 0;
        }
        case __NR_setregid: {
            uint32_t r = static_cast<uint32_t>(uc_arg(uc, 0));
            uint32_t e = static_cast<uint32_t>(uc_arg(uc, 1));
            if (r != 0xFFFFFFFFu) g_state.vgid = r;
            if (e != 0xFFFFFFFFu) g_state.vegid = e;
            return 0;
        }
        case __NR_setresuid: {
            uint32_t r = static_cast<uint32_t>(uc_arg(uc, 0));
            uint32_t e = static_cast<uint32_t>(uc_arg(uc, 1));
            uint32_t s = static_cast<uint32_t>(uc_arg(uc, 2));
            if (r != 0xFFFFFFFFu) g_state.vuid = r;
            if (e != 0xFFFFFFFFu) g_state.veuid = e;
            if (s != 0xFFFFFFFFu) g_state.vsuid = s;
            return 0;
        }
        case __NR_setresgid: {
            uint32_t r = static_cast<uint32_t>(uc_arg(uc, 0));
            uint32_t e = static_cast<uint32_t>(uc_arg(uc, 1));
            uint32_t s = static_cast<uint32_t>(uc_arg(uc, 2));
            if (r != 0xFFFFFFFFu) g_state.vgid = r;
            if (e != 0xFFFFFFFFu) g_state.vegid = e;
            if (s != 0xFFFFFFFFu) g_state.vsgid = s;
            return 0;
        }
        case __NR_setgroups: {
            size_t n = static_cast<size_t>(uc_arg(uc, 0));
            auto* list = reinterpret_cast<const uint32_t*>(uc_arg(uc, 1));
            if (n > 32) n = 32;
            for (size_t i = 0; i < n; ++i) g_state.groups[i] = list ? list[i] : 0;
            g_state.ngroups = static_cast<uint32_t>(n);
            return 0;
        }
        case __NR_getgroups: {
            int size = static_cast<int>(uc_arg(uc, 0));
            auto* list = reinterpret_cast<uint32_t*>(uc_arg(uc, 1));
            if (size == 0) return static_cast<long>(g_state.ngroups);
            if (size < static_cast<int>(g_state.ngroups)) return -EINVAL;
            if (list) {
                for (uint32_t i = 0; i < g_state.ngroups; ++i) list[i] = g_state.groups[i];
            }
            return static_cast<long>(g_state.ngroups);
        }
        case __NR_capget: {
            auto* hdr = reinterpret_cast<uint32_t*>(uc_arg(uc, 0));
            auto* data = reinterpret_cast<uint32_t*>(uc_arg(uc, 1));
            if (hdr && data) {
                // Report full capability set for fakeroot (2 words for v3).
                int words = (hdr[0] == 0x19980330u) ? 1 : 2;
                for (int i = 0; i < words; ++i) {
                    data[i * 3 + 0] = 0xFFFFFFFFu;
                    data[i * 3 + 1] = 0xFFFFFFFFu;
                    data[i * 3 + 2] = 0;
                }
            }
            return 0;
        }
        case __NR_capset: return 0;
        default: return -ENOSYS;
    }
}

}  // namespace plx
