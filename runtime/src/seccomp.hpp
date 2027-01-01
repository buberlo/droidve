#pragma once

namespace plx {

// Distinguish our emulation requests from denials by the Android app sandbox.
constexpr int kGuestTrap = 0x4456;

// Registers SIGSYS handler (via host libc so SA_RESTORER is populated on x86_64)
// and installs the selective seccomp-BPF filter:
//   - arch check (AUDIT_ARCH_CURRENT -> else KILL_PROCESS)
//   - instruction_pointer inside runtime host_ranges -> ALLOW
//   - mprotect without PROT_EXEC -> ALLOW
//   - explicit trapped syscalls (paths, execve, fakeroot, sigsys/seccomp guard, SysV SHM) -> TRAP
//   - everything else (read/write/futex/epoll/mmap/brk/clock_gettime/...) -> ALLOW
void install_seccomp_and_signals(bool use_guest_altstack);

}  // namespace plx
