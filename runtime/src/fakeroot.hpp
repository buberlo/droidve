#pragma once

#include <stdint.h>

#include "arch.hpp"

namespace plx {

constexpr uint32_t kPlxStatMagic = 0x504C5853u;  // "PLXS"
constexpr const char* kPlxStatXattr = "user.plx.stat";

struct PlxStatXattr {
    uint32_t magic;
    uint32_t uid;
    uint32_t gid;
    uint32_t mode;
};

void fakeroot_patch_kstat(const char* host_path, int fd, bool is_lstat, KernelStat* st);
void fakeroot_patch_statx(const char* host_path, int fd, bool nofollow, KernelStatx* stx);

long sys_fakeroot_fchmodat(int dirfd, const char* guest_path, uint32_t mode, int flags);
long sys_fakeroot_fchmod(int fd, uint32_t mode);
long sys_fakeroot_fchownat(int dirfd, const char* guest_path, uint32_t uid, uint32_t gid, int flags);
long sys_fakeroot_fchown(int fd, uint32_t uid, uint32_t gid);
long sys_fakeroot_mknodat(int dirfd, const char* guest_path, uint32_t mode, uint64_t dev);

long sys_fakeroot_id(long nr, ucontext_t* uc);

}  // namespace plx
