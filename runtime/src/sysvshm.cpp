// Modified for DroidVE on 2026-12-30. See NOTICE for upstream attribution.
#include "sysvshm.hpp"

#include <errno.h>
#include <fcntl.h>
#include <linux/futex.h>
#include <sys/ipc.h>
#include <sys/mman.h>
#include <sys/shm.h>

#include "arch.hpp"
#include "path.hpp"
#include "rt_util.hpp"
#include "state.hpp"

namespace plx {

namespace {

// Track local mappings inside this process so shmdt can unmap cleanly.
struct LocalMap {
    void* addr;
    uint64_t size;
    int32_t shmid;
};
constexpr size_t kMaxLocalMaps = 128;
LocalMap g_local_maps[kMaxLocalMaps];

void lock_table() {
    uint32_t expected = 0;
    while (!g_state.shm_table->lock.compare_exchange_weak(expected, 1, std::memory_order_acquire)) {
        expected = 0;
        raw_syscall6(__NR_futex,
                     reinterpret_cast<long>(&g_state.shm_table->lock),
                     FUTEX_WAIT, 1, 0, 0, 0);
    }
}

void unlock_table() {
    g_state.shm_table->lock.store(0, std::memory_order_release);
    raw_syscall6(__NR_futex,
                 reinterpret_cast<long>(&g_state.shm_table->lock),
                 FUTEX_WAKE, 1, 0, 0, 0);
}

void shm_file_path(int32_t shmid, char* out, size_t cap) {
    char num[24];
    rt_u64_to_dec(static_cast<uint64_t>(shmid), num, sizeof(num));
    out[0] = '\0';
    rt_str_append(out, cap, g_state.shm_dir);
    rt_str_append(out, cap, "/.plx-sysv-");
    rt_str_append(out, cap, g_state.instance_id);
    rt_str_append(out, cap, "-");
    rt_str_append(out, cap, num);
}

int find_slot_by_id(int32_t shmid) {
    for (size_t i = 0; i < kMaxShmSlots; ++i) {
        if (g_state.shm_table->slots[i].used && g_state.shm_table->slots[i].shmid == shmid) {
            return static_cast<int>(i);
        }
    }
    return -1;
}

int find_slot_by_key(int32_t key) {
    if (key == IPC_PRIVATE) return -1;
    for (size_t i = 0; i < kMaxShmSlots; ++i) {
        if (g_state.shm_table->slots[i].used &&
            !g_state.shm_table->slots[i].marked_rm &&
            g_state.shm_table->slots[i].key == key) {
            return static_cast<int>(i);
        }
    }
    return -1;
}

int find_free_slot() {
    for (size_t i = 0; i < kMaxShmSlots; ++i) {
        if (!g_state.shm_table->slots[i].used) return static_cast<int>(i);
    }
    return -1;
}

bool prepare_shm_dir(const char* guest_dir) {
    // Resolve absolute symlinks such as /dev/shm -> /run/shm inside the guest.
    bool passthrough = false;
    if (resolve_path(AT_FDCWD, guest_dir, g_state.shm_dir, sizeof(g_state.shm_dir),
                     true, &passthrough) < 0 || passthrough) return false;
    long rc = raw_syscall3(__NR_mkdirat, AT_FDCWD, reinterpret_cast<long>(g_state.shm_dir), 0755);
    return rc == 0 || rc == -EEXIST;
}

}  // namespace

bool sysvshm_init() {
    if (!prepare_shm_dir("/dev") || !prepare_shm_dir("/dev/shm")) return false;
    // Reserve room for all suffixes, including a ten-digit positive shmid.
    if (rt_strlen(g_state.shm_dir) + sizeof("/.plx-sysv--2147483647") +
        rt_strlen(g_state.instance_id) > kMaxPath) return false;
    uint64_t sz = rt_align_up(sizeof(ShmTable), g_state.page_size ? g_state.page_size : 4096);
    long addr = raw_syscall6(__NR_mmap, 0, static_cast<long>(sz), PROT_READ | PROT_WRITE,
                             MAP_SHARED | MAP_ANONYMOUS, -1, 0);
    if (addr < 0 && addr > -4096) return false;
    g_state.shm_table = reinterpret_cast<ShmTable*>(addr);
    g_state.shm_table_size = sz;
    rt_memset(g_state.shm_table, 0, sz);
    g_state.shm_table->next_id = 1;
    rt_memset(g_local_maps, 0, sizeof(g_local_maps));
    return true;
}

long sys_shmget(int key, size_t size, int shmflg) {
    if (!g_state.shm_table) return -ENOSYS;
    lock_table();

    int idx = find_slot_by_key(key);
    if (idx >= 0) {
        if ((shmflg & IPC_CREAT) && (shmflg & IPC_EXCL)) {
            unlock_table();
            return -EEXIST;
        }
        if (size > g_state.shm_table->slots[idx].size) {
            unlock_table();
            return -EINVAL;
        }
        int id = g_state.shm_table->slots[idx].shmid;
        unlock_table();
        return id;
    }

    if (key != IPC_PRIVATE && !(shmflg & IPC_CREAT)) {
        unlock_table();
        return -ENOENT;
    }
    if (size == 0) {
        unlock_table();
        return -EINVAL;
    }

    idx = find_free_slot();
    if (idx < 0) {
        unlock_table();
        return -ENOSPC;
    }

    int32_t shmid = g_state.shm_table->next_id++;
    if (g_state.shm_table->next_id <= 0) g_state.shm_table->next_id = 1;

    uint64_t aligned = rt_align_up(size, g_state.page_size ? g_state.page_size : 4096);
    char path[kMaxPath];
    shm_file_path(shmid, path, sizeof(path));
    long fd = raw_syscall4(__NR_openat, AT_FDCWD, reinterpret_cast<long>(path),
                           O_CREAT | O_RDWR | O_TRUNC | O_NOFOLLOW | O_CLOEXEC, 0600);
    if (fd < 0) {
        unlock_table();
        return fd;
    }
    long tr = raw_syscall2(__NR_ftruncate, fd, static_cast<long>(aligned));
    raw_syscall1(__NR_close, fd);
    if (tr < 0) {
        raw_syscall3(__NR_unlinkat, AT_FDCWD, reinterpret_cast<long>(path), 0);
        unlock_table();
        return tr;
    }

    ShmSlot& s = g_state.shm_table->slots[idx];
    s.used = 1;
    s.key = key;
    s.shmid = shmid;
    s.mode = static_cast<uint32_t>(shmflg & 0777);
    s.uid = g_state.veuid;
    s.gid = g_state.vegid;
    s.marked_rm = 0;
    s.nattch = 0;
    s.size = aligned;

    unlock_table();
    return shmid;
}

long sys_shmat(int shmid, const void* shmaddr, int shmflg) {
    if (!g_state.shm_table) return -ENOSYS;
    lock_table();
    int idx = find_slot_by_id(shmid);
    if (idx < 0) {
        unlock_table();
        return -EINVAL;
    }
    ShmSlot& s = g_state.shm_table->slots[idx];
    uint64_t sz = s.size;
    char path[kMaxPath];
    shm_file_path(shmid, path, sizeof(path));
    int oflags = (shmflg & SHM_RDONLY) ? O_RDONLY : O_RDWR;
    long fd = raw_syscall4(__NR_openat, AT_FDCWD, reinterpret_cast<long>(path), oflags | O_NOFOLLOW | O_CLOEXEC, 0);
    if (fd < 0) {
        unlock_table();
        return fd;
    }
    int prot = PROT_READ | ((shmflg & SHM_RDONLY) ? 0 : PROT_WRITE);
    int mflags = MAP_SHARED | (shmaddr ? MAP_FIXED : 0);
    long addr = raw_syscall6(__NR_mmap, reinterpret_cast<long>(shmaddr), static_cast<long>(sz),
                             prot, mflags, fd, 0);
    raw_syscall1(__NR_close, fd);
    if (addr < 0 && addr > -4096) {
        unlock_table();
        return addr;
    }
    s.nattch++;
    for (size_t i = 0; i < kMaxLocalMaps; ++i) {
        if (g_local_maps[i].addr == nullptr) {
            g_local_maps[i] = {reinterpret_cast<void*>(addr), sz, shmid};
            break;
        }
    }
    unlock_table();
    return addr;
}

long sys_shmdt(const void* shmaddr) {
    if (!g_state.shm_table) return -ENOSYS;
    lock_table();
    int found = -1;
    for (size_t i = 0; i < kMaxLocalMaps; ++i) {
        if (g_local_maps[i].addr == shmaddr) {
            found = static_cast<int>(i);
            break;
        }
    }
    if (found < 0) {
        unlock_table();
        return -EINVAL;
    }
    uint64_t sz = g_local_maps[found].size;
    int32_t shmid = g_local_maps[found].shmid;
    g_local_maps[found] = {nullptr, 0, 0};
    raw_syscall2(__NR_munmap, reinterpret_cast<long>(shmaddr), static_cast<long>(sz));

    int idx = find_slot_by_id(shmid);
    if (idx >= 0) {
        ShmSlot& s = g_state.shm_table->slots[idx];
        if (s.nattch > 0) s.nattch--;
        if (s.marked_rm && s.nattch == 0) {
            char path[kMaxPath];
            shm_file_path(shmid, path, sizeof(path));
            raw_syscall3(__NR_unlinkat, AT_FDCWD, reinterpret_cast<long>(path), 0);
            s.used = 0;
        }
    }
    unlock_table();
    return 0;
}

long sys_shmctl(int shmid, int cmd, void* buf) {
    if (!g_state.shm_table) return -ENOSYS;
    lock_table();
    int idx = find_slot_by_id(shmid);
    if (idx < 0) {
        unlock_table();
        return -EINVAL;
    }
    ShmSlot& s = g_state.shm_table->slots[idx];
    switch (cmd & 0xFF) {
        case IPC_RMID: {
            s.marked_rm = 1;
            if (s.nattch == 0) {
                char path[kMaxPath];
                shm_file_path(shmid, path, sizeof(path));
                raw_syscall3(__NR_unlinkat, AT_FDCWD, reinterpret_cast<long>(path), 0);
                s.used = 0;
            }
            unlock_table();
            return 0;
        }
        case IPC_STAT: {
            if (!buf) {
                unlock_table();
                return -EFAULT;
            }
            auto* ds = static_cast<struct shmid_ds*>(buf);
            rt_memset(ds, 0, sizeof(*ds));
            ds->shm_perm.__key = s.key;
            ds->shm_perm.uid = s.uid;
            ds->shm_perm.gid = s.gid;
            ds->shm_perm.cuid = s.uid;
            ds->shm_perm.cgid = s.gid;
            ds->shm_perm.mode = static_cast<unsigned short>(s.mode);
            ds->shm_segsz = s.size;
            ds->shm_nattch = s.nattch;
            unlock_table();
            return 0;
        }
        case IPC_SET: {
            if (!buf) {
                unlock_table();
                return -EFAULT;
            }
            auto* ds = static_cast<const struct shmid_ds*>(buf);
            s.uid = ds->shm_perm.uid;
            s.gid = ds->shm_perm.gid;
            s.mode = ds->shm_perm.mode & 0777;
            unlock_table();
            return 0;
        }
        default:
            unlock_table();
            return -EINVAL;
    }
}

}  // namespace plx
