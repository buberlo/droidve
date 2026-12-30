#include "path.hpp"

#include <errno.h>
#include <fcntl.h>
#include <sys/stat.h>

#include "arch.hpp"
#include "rt_util.hpp"
#include "state.hpp"

namespace plx {

namespace {

constexpr int kMaxSymlinkDepth = 40;

bool starts_with_dir(const char* path, const char* prefix, size_t plen) {
    if (!plen || !path) return false;
    if (rt_strncmp(path, prefix, plen) != 0) return false;
    return path[plen] == '\0' || path[plen] == '/';
}

// Virtual paths backed directly by host kernel filesystems (excluding /dev/shm and /proc/self/exe).
bool is_host_passthrough_vpath(const char* vpath) {
    if (rt_strcmp(vpath, "/dev/null") == 0 ||
        rt_strcmp(vpath, "/dev/zero") == 0 ||
        rt_strcmp(vpath, "/dev/urandom") == 0 ||
        rt_strcmp(vpath, "/dev/random") == 0 ||
        rt_strcmp(vpath, "/dev/full") == 0 ||
        rt_strcmp(vpath, "/dev/tty") == 0 ||
        rt_strcmp(vpath, "/dev/ptmx") == 0 ||
        starts_with_dir(vpath, "/dev/pts", 8)) {
        return true;
    }
    if (starts_with_dir(vpath, "/sys", 4)) return true;
    if (starts_with_dir(vpath, "/proc", 5)) {
        if (rt_strcmp(vpath, "/proc/self/exe") == 0) return false;
        // /proc/<self_pid>/exe handled separately.
        if (rt_strncmp(vpath, "/proc/", 6) == 0) {
            uint64_t pid = 0;
            int cur_pid = static_cast<int>(raw_syscall0(__NR_getpid));
            if (rt_dec_to_u64(vpath + 6, pid) && static_cast<int>(pid) == cur_pid) {
                const char* p = vpath + 6;
                while (*p >= '0' && *p <= '9') ++p;
                if (rt_strcmp(p, "/exe") == 0) return false;
            }
        }
        return true;
    }
    return false;
}

bool is_proc_self_exe(const char* vpath) {
    if (rt_strcmp(vpath, "/proc/self/exe") == 0) return true;
    if (rt_strncmp(vpath, "/proc/", 6) == 0) {
        uint64_t pid = 0;
        const char* p = vpath + 6;
        int cur_pid = static_cast<int>(raw_syscall0(__NR_getpid));
        if (rt_dec_to_u64(p, pid) && static_cast<int>(pid) == cur_pid) {
            while (*p >= '0' && *p <= '9') ++p;
            return rt_strcmp(p, "/exe") == 0;
        }
    }
    return false;
}

void vpath_pop(char* vpath, size_t& vlen) {
    if (vlen <= 1) {
        vpath[0] = '/';
        vpath[1] = '\0';
        vlen = 1;
        return;
    }
    while (vlen > 1 && vpath[vlen - 1] != '/') --vlen;
    if (vlen > 1) --vlen;
    vpath[vlen] = '\0';
}

bool vpath_push(char* vpath, size_t& vlen, size_t cap, const char* comp, size_t clen) {
    if (clen == 0 || (clen == 1 && comp[0] == '.')) return true;
    if (clen == 2 && comp[0] == '.' && comp[1] == '.') {
        vpath_pop(vpath, vlen);
        return true;
    }
    size_t need = (vlen > 1 ? 1 : 0) + clen + 1;
    if (vlen + need > cap) return false;
    if (vlen > 1) vpath[vlen++] = '/';
    rt_memcpy(vpath + vlen, comp, clen);
    vlen += clen;
    vpath[vlen] = '\0';
    return true;
}

int map_vpath_to_host(const char* vpath, char* host_out, size_t host_cap, bool* passthrough) {
    if (is_proc_self_exe(vpath) && g_state.exe_vpath[0] == '/') {
        return map_vpath_to_host(g_state.exe_vpath, host_out, host_cap, passthrough);
    }
    if (is_host_passthrough_vpath(vpath)) {
        if (passthrough) *passthrough = true;
        return rt_str_copy(host_out, host_cap, vpath) ? 0 : -ENAMETOOLONG;
    }
    if (g_state.phone_dir_len > 0 && starts_with_dir(vpath, "/mnt/phone", 10)) {
        if (passthrough) *passthrough = true;
        const char* tail = vpath + 10;
        if (!rt_str_copy(host_out, host_cap, g_state.phone_dir)) return -ENAMETOOLONG;
        if (tail[0] && !rt_str_append(host_out, host_cap, tail)) return -ENAMETOOLONG;
        return 0;
    }
    if (passthrough) *passthrough = false;
    if (!rt_str_copy(host_out, host_cap, g_state.rootfs)) return -ENAMETOOLONG;
    if (rt_strcmp(vpath, "/") != 0) {
        if (!rt_str_append(host_out, host_cap, vpath)) return -ENAMETOOLONG;
    }
    return 0;
}

int get_dirfd_vpath(int dirfd, char* vpath_out, size_t cap, bool* host_only) {
    if (host_only) *host_only = false;
    if (dirfd == AT_FDCWD) {
        char cwd[kMaxPath];
        long r = raw_syscall2(__NR_getcwd, reinterpret_cast<long>(cwd), sizeof(cwd));
        if (r >= 0 && host_to_guest_path(cwd, vpath_out, cap) == 0) return 0;
        if (g_state.cwd_vpath[0] == '/') {
            return rt_str_copy(vpath_out, cap, g_state.cwd_vpath) ? 0 : -ENAMETOOLONG;
        }
        return rt_str_copy(vpath_out, cap, "/") ? 0 : -ENAMETOOLONG;
    }
    if (dirfd < 0) return -EBADF;
    char link_path[64];
    char num[24];
    rt_u64_to_dec(static_cast<uint64_t>(dirfd), num, sizeof(num));
    link_path[0] = '\0';
    rt_str_append(link_path, sizeof(link_path), "/proc/self/fd/");
    rt_str_append(link_path, sizeof(link_path), num);

    char host_dir[kMaxPath];
    long r = raw_syscall4(__NR_readlinkat, AT_FDCWD, reinterpret_cast<long>(link_path),
                          reinterpret_cast<long>(host_dir), sizeof(host_dir) - 1);
    if (r < 0) return static_cast<int>(r);
    host_dir[r] = '\0';
    if (host_to_guest_path(host_dir, vpath_out, cap) == 0) return 0;
    // Host passthrough directory (e.g., /proc or /sys).
    if (host_only) *host_only = true;
    return rt_str_copy(vpath_out, cap, host_dir) ? 0 : -ENAMETOOLONG;
}

}  // namespace

bool is_inside_rootfs(const char* host_path) {
    if (!host_path || g_state.rootfs_len == 0) return false;
    return starts_with_dir(host_path, g_state.rootfs, g_state.rootfs_len);
}

int host_to_guest_path(const char* host_path, char* guest_out, size_t guest_cap) {
    if (!host_path || !guest_cap) return -1;
    if (starts_with_dir(host_path, g_state.rootfs, g_state.rootfs_len)) {
        const char* rest = host_path + g_state.rootfs_len;
        if (rest[0] == '\0') return rt_str_copy(guest_out, guest_cap, "/") ? 0 : -1;
        return rt_str_copy(guest_out, guest_cap, rest) ? 0 : -1;
    }
    if (g_state.phone_dir_len > 0 && starts_with_dir(host_path, g_state.phone_dir, g_state.phone_dir_len)) {
        const char* rest = host_path + g_state.phone_dir_len;
        if (!rt_str_copy(guest_out, guest_cap, "/mnt/phone")) return -1;
        if (rest[0] && !rt_str_append(guest_out, guest_cap, rest)) return -1;
        return 0;
    }
    return -1;
}

int resolve_path(int dirfd,
                 const char* guest_path,
                 char* host_out,
                 size_t host_cap,
                 bool follow_final,
                 bool* is_passthrough,
                 char* vpath_out,
                 size_t vpath_cap) {
    if (!guest_path) return -EFAULT;
    if (guest_path[0] == '\0') return -ENOENT;

    char vpath[kMaxPath];
    size_t vlen = 1;
    vpath[0] = '/';
    vpath[1] = '\0';

    if (guest_path[0] != '/') {
        bool host_only = false;
        int rc = get_dirfd_vpath(dirfd, vpath, sizeof(vpath), &host_only);
        if (rc < 0) return rc;
        if (host_only) {
            // Relative lookup inside a host directory like /proc or /sys.
            if (!rt_str_copy(host_out, host_cap, vpath)) return -ENAMETOOLONG;
            if (host_out[rt_strlen(host_out) - 1] != '/' && !rt_str_append(host_out, host_cap, "/")) return -ENAMETOOLONG;
            if (!rt_str_append(host_out, host_cap, guest_path)) return -ENAMETOOLONG;
            if (is_passthrough) *is_passthrough = true;
            if (vpath_out && vpath_cap) rt_str_copy(vpath_out, vpath_cap, host_out);
            return 0;
        }
        vlen = rt_strlen(vpath);
    }

    char remaining[kMaxPath];
    if (!rt_str_copy(remaining, sizeof(remaining), guest_path)) return -ENAMETOOLONG;

    int depth = 0;
    const char* cur = remaining;

    while (*cur) {
        while (*cur == '/') ++cur;
        if (*cur == '\0') break;

        const char* start = cur;
        while (*cur && *cur != '/') ++cur;
        size_t clen = static_cast<size_t>(cur - start);
        bool has_more = false;
        for (const char* t = cur; *t; ++t) {
            if (*t != '/') {
                has_more = true;
                break;
            }
        }

        if (!vpath_push(vpath, vlen, sizeof(vpath), start, clen)) return -ENAMETOOLONG;

        // Do not dereference symlinks inside /proc, /sys, /dev/* passthrough, or /mnt/phone.
        bool pass = false;
        if (is_host_passthrough_vpath(vpath) || (g_state.phone_dir_len > 0 && starts_with_dir(vpath, "/mnt/phone", 10))) {
            // Append remaining verbatim and pass directly to host.
            while (*cur) {
                while (*cur == '/') ++cur;
                if (!*cur) break;
                const char* s2 = cur;
                while (*cur && *cur != '/') ++cur;
                if (!vpath_push(vpath, vlen, sizeof(vpath), s2, static_cast<size_t>(cur - s2))) return -ENAMETOOLONG;
            }
            break;
        }

        // Special virtual link /proc/self/exe
        if (is_proc_self_exe(vpath)) {
            if (!follow_final && !has_more) break;
            if (g_state.exe_vpath[0] == '/') {
                if (!rt_str_copy(vpath, sizeof(vpath), g_state.exe_vpath)) return -ENAMETOOLONG;
                vlen = rt_strlen(vpath);
                continue;
            }
        }

        if (!has_more && !follow_final) break;

        char candidate[kMaxPath];
        if (map_vpath_to_host(vpath, candidate, sizeof(candidate), &pass) < 0) return -ENAMETOOLONG;

        char linkbuf[kMaxPath];
        long lr = raw_syscall4(__NR_readlinkat, AT_FDCWD, reinterpret_cast<long>(candidate),
                               reinterpret_cast<long>(linkbuf), sizeof(linkbuf) - 1);
        if (lr >= 0) {
            if (++depth > kMaxSymlinkDepth) return -ELOOP;
            linkbuf[lr] = '\0';

            // Build new remaining = linkbuf + "/" + cur
            char next_rem[kMaxPath];
            size_t tail_len = rt_strlen(cur);
            if (static_cast<size_t>(lr) + (tail_len ? 1 + tail_len : 0) + 1 > sizeof(next_rem)) {
                return -ENAMETOOLONG;
            }
            rt_memcpy(next_rem, linkbuf, static_cast<size_t>(lr));
            size_t pos = static_cast<size_t>(lr);
            if (tail_len > 0) {
                next_rem[pos++] = '/';
                rt_memcpy(next_rem + pos, cur, tail_len);
                pos += tail_len;
            }
            next_rem[pos] = '\0';
            rt_memcpy(remaining, next_rem, pos + 1);
            cur = remaining;

            if (linkbuf[0] == '/') {
                vpath[0] = '/';
                vpath[1] = '\0';
                vlen = 1;
            } else {
                vpath_pop(vpath, vlen);
            }
        }
        // Negative readlinkat (EINVAL = not symlink, ENOENT = missing file) simply continues.
    }

    if (vpath_out && vpath_cap) {
        if (!rt_str_copy(vpath_out, vpath_cap, vpath)) return -ENAMETOOLONG;
    }
    return map_vpath_to_host(vpath, host_out, host_cap, is_passthrough);
}

}  // namespace plx
