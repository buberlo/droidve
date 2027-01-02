// Modified for DroidVE on 2026-12-30. See NOTICE for upstream attribution.
#pragma once

#include <atomic>
#include <stddef.h>
#include <stdint.h>

namespace plx {

// Keep SIGSYS handler call chains well under Go's 32 KiB per-thread gsignal stack.
constexpr size_t kMaxPath = 1024;
constexpr size_t kMaxRanges = 32;
constexpr size_t kAltStackSize = 256 * 1024;
constexpr size_t kMaxShmSlots = 256;

struct AddrRange {
    uint64_t start;
    uint64_t end;
};

struct ShmSlot {
    uint32_t used;
    int32_t key;
    int32_t shmid;
    uint32_t mode;
    uint32_t uid;
    uint32_t gid;
    uint32_t marked_rm;
    uint32_t nattch;
    uint64_t size;
};

struct ShmTable {
    std::atomic<uint32_t> lock;
    int32_t next_id;
    ShmSlot slots[kMaxShmSlots];
};

struct PlxState {
    char rootfs[kMaxPath];
    size_t rootfs_len;
    char phone_dir[kMaxPath];
    size_t phone_dir_len;
    char exe_vpath[kMaxPath];
    char runtime_exe[kMaxPath];
    char cwd_vpath[kMaxPath];

    uint64_t page_size;
    uint64_t hwcap;
    uint64_t hwcap2;
    uint64_t vdso_addr;
    uint64_t clktck;

    AddrRange host_ranges[kMaxRanges];
    size_t host_range_count;
    AddrRange runtime_ranges[kMaxRanges];
    size_t runtime_range_count;

    uint64_t altstack_base;
    uint64_t altstack_size;
    uint64_t cmdline_base;
    uint64_t cmdline_cap;
    uint64_t cmdline_len;
    uint64_t auxv_base;
    uint64_t auxv_cap;
    uint64_t auxv_len;

    uint32_t vuid;
    uint32_t veuid;
    uint32_t vsuid;
    uint32_t vgid;
    uint32_t vegid;
    uint32_t vsgid;
    uint32_t ngroups;
    uint32_t groups[32];

    bool fakeroot;
    bool verbose;
    int log_fd;
    char instance_id[65];
    char hostname[65];

    char shm_dir[kMaxPath];
    ShmTable* shm_table;
    uint64_t shm_table_size;
};

extern PlxState g_state;

}  // namespace plx
