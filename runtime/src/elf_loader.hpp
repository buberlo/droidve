#pragma once

#include <stdint.h>

#include "arch.hpp"

namespace plx {

struct GuestEntry {
    uint64_t sp;
    uint64_t pc;
};

// Loads an ELF64 executable (or #! script up to 4 levels deep) into the current process address
// space via O_RDONLY mmap(), builds a fresh guest stack + auxv, and writes {new_sp, entry_pc}.
//
// When uc == nullptr (initial launch from main()), caller jumps via plx_jump_to_guest().
// When uc != nullptr (execve/execveat inside on_sigsys), clears old guest VMAs safely and
// prepares uc so rt_sigreturn transfers control straight into ld-linux (or static entry).
//
// Returns 0 on success or negative -errno on failure.
int load_and_exec(int dirfd,
                  const char* guest_path,
                  const char* const* argv,
                  const char* const* envp,
                  int execveat_flags,
                  ucontext_t* uc,
                  GuestEntry* out_entry);

// Helper used at initial startup to record executable ranges of our runtime + vdso/vvar.
void capture_host_ranges();

// Record the guest argv served by /proc/self/cmdline. Emulated exec does not
// update the kernel's saved command line, and Rust reads that file for argv[0].
void save_guest_cmdline(char* const* argv, size_t argc);
void save_guest_auxv(uint64_t sp);

// Real execve disables the alternate signal stack. Emulated exec must do the same
// before the previous stack mapping is released.
void disable_guest_altstack();
void reset_altstack_views();

}  // namespace plx
