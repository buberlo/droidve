#pragma once

#include <stddef.h>

namespace plx {

// Resolves a guest path (relative to dirfd or AT_FDCWD) into a host path inside rootfs
// (or a passthrough host node for /dev/*, /proc/*, /sys/*, /mnt/phone).
// Returns 0 on success or negative -errno on error.
int resolve_path(int dirfd,
                 const char* guest_path,
                 char* host_out,
                 size_t host_cap,
                 bool follow_final,
                 bool* is_passthrough = nullptr,
                 char* vpath_out = nullptr,
                 size_t vpath_cap = 0);

// Converts a host absolute path back into a guest virtual path (for getcwd/readlink).
// Returns 0 if converted, or -1 if outside rootfs/phone_dir.
int host_to_guest_path(const char* host_path, char* guest_out, size_t guest_cap);

// Checks whether a host path resides inside g_state.rootfs (eligible for fakeroot xattr).
bool is_inside_rootfs(const char* host_path);

}  // namespace plx
